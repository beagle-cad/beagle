//go:build windows

package sysprint

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"math"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"beagle/internal/printing"
)

var (
	winspool = syscall.NewLazyDLL("winspool.drv")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")

	procEnumPrinters       = winspool.NewProc("EnumPrintersW")
	procGetDefaultPrinter  = winspool.NewProc("GetDefaultPrinterW")
	procOpenPrinter        = winspool.NewProc("OpenPrinterW")
	procClosePrinter       = winspool.NewProc("ClosePrinter")
	procDocumentProperties = winspool.NewProc("DocumentPropertiesW")

	procCreateDC         = gdi32.NewProc("CreateDCW")
	procDeleteDC         = gdi32.NewProc("DeleteDC")
	procStartDoc         = gdi32.NewProc("StartDocW")
	procEndDoc           = gdi32.NewProc("EndDoc")
	procAbortDoc         = gdi32.NewProc("AbortDoc")
	procStartPage        = gdi32.NewProc("StartPage")
	procEndPage          = gdi32.NewProc("EndPage")
	procGetDeviceCaps    = gdi32.NewProc("GetDeviceCaps")
	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procSelectObject     = gdi32.NewProc("SelectObject")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procGetStockObject   = gdi32.NewProc("GetStockObject")
	procSetPolyFillMode  = gdi32.NewProc("SetPolyFillMode")
	procPolyPolygon      = gdi32.NewProc("PolyPolygon")
	procSaveDC           = gdi32.NewProc("SaveDC")
	procRestoreDC        = gdi32.NewProc("RestoreDC")
	procIntersectClip    = gdi32.NewProc("IntersectClipRect")
	procCreateFont       = gdi32.NewProc("CreateFontW")
	procTextOut          = gdi32.NewProc("TextOutW")
	procSetBkMode        = gdi32.NewProc("SetBkMode")
	procSetTextAlign     = gdi32.NewProc("SetTextAlign")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
)

const (
	printerEnumLocal       = 2
	printerEnumConnections = 4

	dmOutBuffer = 2
	dmInPrompt  = 4
	dmInBuffer  = 8

	// DEVMODEW: dmFields and the fields used, by byte offset.
	offFields      = 72
	offOrientation = 76
	offPaperSize   = 78
	offPaperLength = 80
	offPaperWidth  = 82
	offCopies      = 86
	offColor       = 92

	dmOrientation = 0x1
	dmPaperSize   = 0x2
	dmPaperLength = 0x4
	dmPaperWidth  = 0x8

	logPixelsX      = 88
	logPixelsY      = 90
	physicalOffsetX = 112
	physicalOffsetY = 113

	nullPen = 8
	winding = 2
)

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

// Printers lists the system's printers in the system's order (as
// Eagle's Print dialog lists them).
func Printers() []string {
	var need, n uint32
	flags := uintptr(printerEnumLocal | printerEnumConnections)
	procEnumPrinters.Call(flags, 0, 4, 0, 0, uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&n)))
	if need == 0 {
		return nil
	}
	buf := make([]byte, need)
	r, _, _ := procEnumPrinters.Call(flags, 0, 4, uintptr(unsafe.Pointer(&buf[0])), uintptr(need),
		uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&n)))
	if r == 0 || n == 0 {
		return nil
	}
	// PRINTER_INFO_4W: the printer's name, its server's name, attributes.
	type info4 struct {
		name, server *uint16
		attributes   uint32
	}
	infos := unsafe.Slice((*info4)(unsafe.Pointer(&buf[0])), n)
	var out []string
	for _, in := range infos {
		out = append(out, syscall.UTF16ToString(unsafe.Slice(in.name, wcslen(in.name))))
	}
	runtime.KeepAlive(buf)
	return out
}

func wcslen(p *uint16) int {
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), 2*n)) != 0 {
		n++
	}
	return n
}

// Default is the system's default printer.
func Default() string {
	var n uint32
	procGetDefaultPrinter.Call(0, uintptr(unsafe.Pointer(&n)))
	if n == 0 {
		return ""
	}
	b := make([]uint16, n)
	if r, _, _ := procGetDefaultPrinter.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(b)
}

// devMode returns the printer's setup: setup merged into the driver's
// current one (the driver's own when setup is nil), after the driver's
// dialog when prompt (owner: the dialog's parent window). ok is false
// when the dialog was cancelled.
func devMode(printer string, setup []byte, prompt bool, owner uintptr) (dm []byte, ok bool, err error) {
	var h uintptr
	name := utf16(printer)
	if r, _, e := procOpenPrinter.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&h)), 0); r == 0 {
		return nil, false, fmt.Errorf("printer %s: %v", printer, e)
	}
	defer procClosePrinter.Call(h)
	size, _, _ := procDocumentProperties.Call(0, h, uintptr(unsafe.Pointer(name)), 0, 0, 0)
	if int32(size) <= 0 {
		return nil, false, fmt.Errorf("printer %s: no setup", printer)
	}
	out := make([]byte, int32(size))
	mode := uintptr(dmOutBuffer)
	var in []byte
	if len(setup) > 0 {
		// A setup kept from another driver version may be shorter or
		// longer: the driver merges what it knows.
		in = make([]byte, max(len(setup), len(out)))
		copy(in, setup)
		mode |= dmInBuffer
	}
	if prompt {
		mode |= dmInPrompt
	} else {
		owner = 0
	}
	var inp uintptr
	if in != nil {
		inp = uintptr(unsafe.Pointer(&in[0]))
	}
	r, _, _ := procDocumentProperties.Call(owner, h, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&out[0])), inp, mode)
	runtime.KeepAlive(in)
	switch int32(r) {
	case 1: // IDOK
		return out, true, nil
	case 2: // IDCANCEL
		return nil, false, nil
	}
	return nil, false, fmt.Errorf("printer %s: its setup can't be read", printer)
}

// Describe reads a printer's setup for the Print dialog: color or
// monochrome, copies.
func Describe(printer string, setup []byte) (Info, error) {
	dm, _, err := devMode(printer, setup, false, 0)
	if err != nil {
		return Info{}, err
	}
	le := binary.LittleEndian
	return Info{Color: le.Uint16(dm[offColor:]) == 2, Copies: max(1, int(int16(le.Uint16(dm[offCopies:]))))}, nil
}

// Configure shows the printer's own setup dialog (the "..." beside the
// printer); it returns the new setup, or nil when cancelled.
func Configure(printer string, setup []byte, owner uintptr) ([]byte, error) {
	dm, ok, err := devMode(printer, setup, true, owner)
	if err != nil || !ok {
		return nil, err
	}
	return dm, nil
}

// paperCodes are Windows' DMPAPER numbers of the Print dialog's papers.
var paperCodes = map[string]uint16{"letter": 1, "tabloid": 3, "ledger": 4, "legal": 5, "executive": 7,
	"a3": 8, "a4": 9, "a5": 11, "b4": 12, "b5": 13, "a2": 66, "a6": 70}

// withPaper asks for the layout's paper and orientation in a setup.
func withPaper(dm []byte, j Job) {
	le := binary.LittleEndian
	fields := le.Uint32(dm[offFields:]) | dmOrientation
	orient := uint16(1)
	if j.Landscape {
		orient = 2
	}
	le.PutUint16(dm[offOrientation:], orient)
	if c, ok := paperCodes[strings.ToLower(j.Paper)]; ok {
		le.PutUint16(dm[offPaperSize:], c)
		fields |= dmPaperSize
	} else if w, h, err := printing.PaperSize(j.Paper); err == nil {
		// A custom size, in tenths of a millimetre (portrait).
		le.PutUint16(dm[offPaperSize:], 0)
		le.PutUint16(dm[offPaperLength:], uint16(math.Round(h*10)))
		le.PutUint16(dm[offPaperWidth:], uint16(math.Round(w*10)))
		fields = fields&^dmPaperSize | dmPaperLength | dmPaperWidth
	}
	le.PutUint32(dm[offFields:], fields)
}

// docInfo is DOCINFOW.
type docInfo struct {
	size     int32
	docName  *uint16
	output   *uint16
	dataType *uint16
	flags    uint32
}

func printJob(j Job, layout func(printing.Device) error) error {
	dm, _, err := devMode(j.Printer, j.Setup, false, 0)
	if err != nil {
		return err
	}
	withPaper(dm, j)
	dc, _, e := procCreateDC.Call(uintptr(unsafe.Pointer(utf16("WINSPOOL"))), uintptr(unsafe.Pointer(utf16(j.Printer))), 0,
		uintptr(unsafe.Pointer(&dm[0])))
	runtime.KeepAlive(dm)
	if dc == 0 {
		return fmt.Errorf("printer %s: %v", j.Printer, e)
	}
	defer procDeleteDC.Call(dc)
	di := docInfo{docName: utf16(j.Title)}
	di.size = int32(unsafe.Sizeof(di))
	if j.Output != "" {
		di.output = utf16(j.Output)
	}
	if r, _, e := procStartDoc.Call(dc, uintptr(unsafe.Pointer(&di))); int32(r) <= 0 {
		return fmt.Errorf("printer %s: the print didn't start (%v)", j.Printer, e)
	}
	d := &gdiDevice{dc: dc}
	d.dpiX = float64(caps(dc, logPixelsX))
	d.dpiY = float64(caps(dc, logPixelsY))
	d.offX = float64(caps(dc, physicalOffsetX))
	d.offY = float64(caps(dc, physicalOffsetY))
	err = layout(d)
	if err == nil {
		err = d.endPage()
	}
	if err != nil {
		procAbortDoc.Call(dc)
		return err
	}
	if r, _, _ := procEndDoc.Call(dc); int32(r) <= 0 {
		return errors.New("printer " + j.Printer + ": the print didn't finish")
	}
	return nil
}

func caps(dc uintptr, i int) int32 {
	r, _, _ := procGetDeviceCaps.Call(dc, uintptr(i))
	return int32(r)
}

// gdiDevice draws the layout's pages on a printer's device context.
type gdiDevice struct {
	dc                     uintptr
	dpiX, dpiY, offX, offY float64
	open                   bool
	err                    error
	h                      float64 // the page's height in points
	brushes                map[color.RGBA]uintptr
	pts                    []int32 // x, y pairs of the path's contours
	counts                 []int32
	color                  color.RGBA
}

func (d *gdiDevice) endPage() error {
	if !d.open {
		return d.err
	}
	d.open = false
	stock, _, _ := procGetStockObject.Call(0) // WHITE_BRUSH: releases the page's brush
	procSelectObject.Call(d.dc, stock)
	for _, b := range d.brushes {
		procDeleteObject.Call(b)
	}
	d.brushes = nil
	if r, _, _ := procEndPage.Call(d.dc); int32(r) <= 0 && d.err == nil {
		d.err = errors.New("the printer refused a page")
	}
	return d.err
}

func (d *gdiDevice) NewPage(w, h float64) printing.Surface {
	d.endPage()
	if r, _, _ := procStartPage.Call(d.dc); int32(r) <= 0 && d.err == nil {
		d.err = errors.New("the printer refused a page")
	}
	d.open, d.h, d.brushes = true, h, map[color.RGBA]uintptr{}
	pen, _, _ := procGetStockObject.Call(nullPen)
	procSelectObject.Call(d.dc, pen)
	procSetPolyFillMode.Call(d.dc, winding)
	procSetBkMode.Call(d.dc, 1) // TRANSPARENT
	return d
}

// at converts page points (from the lower left) to device pixels.
func (d *gdiDevice) at(x, y float64) (int32, int32) {
	return int32(math.Round(x/72*d.dpiX - d.offX)), int32(math.Round((d.h-y)/72*d.dpiY - d.offY))
}

func rgb(c color.RGBA) uintptr { return uintptr(c.R) | uintptr(c.G)<<8 | uintptr(c.B)<<16 }

func (d *gdiDevice) Fill(c color.RGBA) {
	d.color = c
	b, ok := d.brushes[c]
	if !ok {
		b, _, _ = procCreateSolidBrush.Call(rgb(c))
		d.brushes[c] = b
	}
	procSelectObject.Call(d.dc, b)
}

func (d *gdiDevice) Path(pts [][2]float64) {
	if len(pts) < 3 {
		return
	}
	for _, p := range pts {
		x, y := d.at(p[0], p[1])
		d.pts = append(d.pts, x, y)
	}
	d.counts = append(d.counts, int32(len(pts)))
}

func (d *gdiDevice) FillPath() {
	if len(d.counts) > 0 {
		procPolyPolygon.Call(d.dc, uintptr(unsafe.Pointer(&d.pts[0])), uintptr(unsafe.Pointer(&d.counts[0])), uintptr(len(d.counts)))
	}
	d.pts, d.counts = d.pts[:0], d.counts[:0]
}

func (d *gdiDevice) Clip(x, y, w, h float64) {
	procSaveDC.Call(d.dc)
	l, t := d.at(x, y+h)
	r, b := d.at(x+w, y)
	procIntersectClip.Call(d.dc, uintptr(l), uintptr(t), uintptr(r), uintptr(b))
}

func (d *gdiDevice) Restore() {
	procRestoreDC.Call(d.dc, ^uintptr(0)) // -1: the last SaveDC
	if b, ok := d.brushes[d.color]; ok {
		procSelectObject.Call(d.dc, b)
	}
}

func (d *gdiDevice) Text(x, y, size float64, s string) {
	height := -int32(math.Round(size / 72 * d.dpiY))
	f, _, _ := procCreateFont.Call(uintptr(height), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0, uintptr(unsafe.Pointer(utf16("Arial"))))
	old, _, _ := procSelectObject.Call(d.dc, f)
	procSetTextColor.Call(d.dc, rgb(d.color))
	procSetTextAlign.Call(d.dc, 24) // TA_BASELINE | TA_LEFT
	px, py := d.at(x, y)
	u, _ := syscall.UTF16FromString(s)
	procTextOut.Call(d.dc, uintptr(px), uintptr(py), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1))
	procSelectObject.Call(d.dc, old)
	procDeleteObject.Call(f)
}

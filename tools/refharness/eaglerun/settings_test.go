package eaglerun

import "testing"

func TestCleanSettings(t *testing.T) {
	in := "# EAGLE Parameter File\r\n" +
		"Brd.CommandPopup.Add.1 = \"X (some.lbr);'X@D:/work/some.lbr'\"\r\n" +
		"Brd.CommandPopup.Display.1 = \"Preset_Top; None 1\"\r\n" +
		"Cam.RecentCAMFiles.1 = \"D:/work/a.cam\"\r\n" +
		"Directories.Epf = \"d:/work\"\r\n" +
		"Directories.Lbr = \"$HOME/EAGLE/libraries;$EAGLEDIR/lbr\"\r\n" +
		"Option.PadNames = \"1\"\r\n" +
		"Printer.Name = \"Some Printer\"\r\n" +
		"Printer.Paper = \"1\"\r\n" +
		"Recent.Brd.1 = \"D:/work/a.brd\"\r\n" +
		"Sch.CommandPopup.Bus.1 = \"I2C;I2C:SCL,SDA\"\r\n" +
		"Sch.CommandPopup.Value.1 = \"1K;\"\r\n"
	want := "# EAGLE Parameter File\r\n" +
		"Brd.CommandPopup.Display.1 = \"Preset_Top; None 1\"\r\n" +
		"Directories.Epf = \"$HOME/EAGLE/projects\"\r\n" +
		"Directories.Lbr = \"$HOME/EAGLE/libraries;$EAGLEDIR/lbr\"\r\n" +
		"Option.PadNames = \"1\"\r\n" +
		"Printer.Paper = \"1\"\r\n" +
		"Sch.CommandPopup.Bus.1 = \"I2C;I2C:SCL,SDA\"\r\n"
	if got := string(CleanSettings([]byte(in))); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := string(CleanSettings([]byte(want))); got != want {
		t.Errorf("a clean file changed:\n%s", got)
	}
}

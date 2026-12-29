<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE eagle SYSTEM "eagle.dtd">
<eagle version="9.6.1">
<drawing>
<settings>
<setting alwaysvectorfont="no"/>
<setting verticaltext="up"/>
</settings>
<grid distance="0.1" unitdist="inch" unit="inch" style="lines" multiple="1" display="no" altdistance="0.01" altunitdist="inch" altunit="inch"/>
<layers>
<layer number="91" name="Nets" color="2" fill="1" visible="no" active="yes"/>
<layer number="92" name="Busses" color="1" fill="1" visible="no" active="yes"/>
<layer number="93" name="Pins" color="2" fill="1" visible="no" active="yes"/>
<layer number="94" name="Symbols" color="4" fill="1" visible="no" active="yes"/>
<layer number="95" name="Names" color="7" fill="1" visible="no" active="yes"/>
<layer number="96" name="Values" color="7" fill="1" visible="no" active="yes"/>
<layer number="97" name="Info" color="7" fill="1" visible="yes" active="yes"/>
<layer number="98" name="Guide" color="6" fill="1" visible="yes" active="yes"/>
</layers>
<schematic xreflabel="%F%N/%S.%C%R" xrefpart="/%S.%C%R">
<libraries>
<library name="calib">
<packages>
<package name="PKG">
<pad name="1" x="0" y="0" drill="0.8"/>
<pad name="2" x="2.54" y="0" drill="0.8"/>
<pad name="3" x="5.08" y="0" drill="0.8"/>
<pad name="12" x="7.62" y="0" drill="0.8"/>
</package>
</packages>
<symbols>
<symbol name="P-POINT">
<pin name="PNAME" x="0" y="0" length="point"/>
</symbol>
<symbol name="P-SHORT">
<pin name="PNAME" x="0" y="0" length="short"/>
</symbol>
<symbol name="P-MIDDLE">
<pin name="PNAME" x="0" y="0" length="middle"/>
</symbol>
<symbol name="P-LONG">
<pin name="PNAME" x="0" y="0"/>
</symbol>
<symbol name="P-VIS-PIN">
<pin name="PNAME" x="0" y="0" visible="pin" length="middle"/>
</symbol>
<symbol name="P-VIS-PAD">
<pin name="PNAME" x="0" y="0" visible="pad" length="middle"/>
</symbol>
<symbol name="P-VIS-OFF">
<pin name="PNAME" x="0" y="0" visible="off" length="middle"/>
</symbol>
<symbol name="P-DOT">
<pin name="PNAME" x="0" y="0" length="middle" function="dot"/>
</symbol>
<symbol name="P-CLK">
<pin name="PNAME" x="0" y="0" length="middle" function="clk"/>
</symbol>
<symbol name="P-DOTCLK">
<pin name="PNAME" x="0" y="0" length="middle" function="dotclk"/>
</symbol>
<symbol name="P-R90">
<pin name="PNAME" x="0" y="0" length="middle" rot="R90"/>
</symbol>
<symbol name="P-R180">
<pin name="PNAME" x="0" y="0" length="middle" rot="R180"/>
</symbol>
<symbol name="P-R270">
<pin name="PNAME" x="0" y="0" length="middle" rot="R270"/>
</symbol>
<symbol name="P-PAD-SHORT">
<pin name="PNAME" x="0" y="0" length="short"/>
</symbol>
<symbol name="P-PAD-MIDDLE">
<pin name="PNAME" x="0" y="0" length="middle"/>
</symbol>
<symbol name="P-PAD-LONG">
<pin name="PNAME" x="0" y="0"/>
</symbol>
<symbol name="P-PAD-R180">
<pin name="PNAME" x="0" y="0" length="middle" rot="R180"/>
</symbol>
<symbol name="P-PAD-R90">
<pin name="PNAME" x="0" y="0" length="middle" rot="R90"/>
</symbol>
<symbol name="P-PAD-MULTI">
<pin name="PNAME" x="0" y="0" length="middle"/>
</symbol>
</symbols>
<devicesets>
<deviceset name="D-P-POINT">
<gates>
<gate name="G$1" symbol="P-POINT" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-SHORT">
<gates>
<gate name="G$1" symbol="P-SHORT" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-MIDDLE">
<gates>
<gate name="G$1" symbol="P-MIDDLE" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-LONG">
<gates>
<gate name="G$1" symbol="P-LONG" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-VIS-PIN">
<gates>
<gate name="G$1" symbol="P-VIS-PIN" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-VIS-PAD">
<gates>
<gate name="G$1" symbol="P-VIS-PAD" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-VIS-OFF">
<gates>
<gate name="G$1" symbol="P-VIS-OFF" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-DOT">
<gates>
<gate name="G$1" symbol="P-DOT" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-CLK">
<gates>
<gate name="G$1" symbol="P-CLK" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-DOTCLK">
<gates>
<gate name="G$1" symbol="P-DOTCLK" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-R90">
<gates>
<gate name="G$1" symbol="P-R90" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-R180">
<gates>
<gate name="G$1" symbol="P-R180" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-R270">
<gates>
<gate name="G$1" symbol="P-R270" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-PAD-SHORT">
<gates>
<gate name="G$1" symbol="P-PAD-SHORT" x="0" y="0"/>
</gates>
<devices>
<device name="" package="PKG">
<connects>
<connect gate="G$1" pin="PNAME" pad="12"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-PAD-MIDDLE">
<gates>
<gate name="G$1" symbol="P-PAD-MIDDLE" x="0" y="0"/>
</gates>
<devices>
<device name="" package="PKG">
<connects>
<connect gate="G$1" pin="PNAME" pad="12"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-PAD-LONG">
<gates>
<gate name="G$1" symbol="P-PAD-LONG" x="0" y="0"/>
</gates>
<devices>
<device name="" package="PKG">
<connects>
<connect gate="G$1" pin="PNAME" pad="12"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-PAD-R180">
<gates>
<gate name="G$1" symbol="P-PAD-R180" x="0" y="0"/>
</gates>
<devices>
<device name="" package="PKG">
<connects>
<connect gate="G$1" pin="PNAME" pad="12"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-PAD-R90">
<gates>
<gate name="G$1" symbol="P-PAD-R90" x="0" y="0"/>
</gates>
<devices>
<device name="" package="PKG">
<connects>
<connect gate="G$1" pin="PNAME" pad="12"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D-P-PAD-MULTI">
<gates>
<gate name="G$1" symbol="P-PAD-MULTI" x="0" y="0"/>
</gates>
<devices>
<device name="" package="PKG">
<connects>
<connect gate="G$1" pin="PNAME" pad="1 2 3"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
</devicesets>
</library>
</libraries>
<attributes>
</attributes>
<variantdefs>
</variantdefs>
<classes>
<class number="0" name="default" width="0" drill="0">
</class>
</classes>
<parts>
<part name="U29" library="calib" deviceset="D-P-POINT" device=""/>
<part name="U30" library="calib" deviceset="D-P-SHORT" device=""/>
<part name="U31" library="calib" deviceset="D-P-MIDDLE" device=""/>
<part name="U32" library="calib" deviceset="D-P-LONG" device=""/>
<part name="U33" library="calib" deviceset="D-P-VIS-PIN" device=""/>
<part name="U34" library="calib" deviceset="D-P-VIS-PAD" device=""/>
<part name="U35" library="calib" deviceset="D-P-VIS-OFF" device=""/>
<part name="U36" library="calib" deviceset="D-P-DOT" device=""/>
<part name="U37" library="calib" deviceset="D-P-CLK" device=""/>
<part name="U38" library="calib" deviceset="D-P-DOTCLK" device=""/>
<part name="U39" library="calib" deviceset="D-P-R90" device=""/>
<part name="U40" library="calib" deviceset="D-P-R180" device=""/>
<part name="U41" library="calib" deviceset="D-P-R270" device=""/>
<part name="U42" library="calib" deviceset="D-P-PAD-SHORT" device=""/>
<part name="U43" library="calib" deviceset="D-P-PAD-MIDDLE" device=""/>
<part name="U44" library="calib" deviceset="D-P-PAD-LONG" device=""/>
<part name="U45" library="calib" deviceset="D-P-PAD-R180" device=""/>
<part name="U46" library="calib" deviceset="D-P-PAD-R90" device=""/>
<part name="U47" library="calib" deviceset="D-P-PAD-MULTI" device=""/>
</parts>
<sheets>
<sheet>
<plain>
<rectangle x1="-4" y1="2" x2="-2" y2="4" layer="98"/>
<rectangle x1="482" y1="-324" x2="484" y2="-322" layer="98"/>
<text x="30" y="-20" size="5" layer="97" font="vector">HHHHH</text>
<text x="90" y="-20" size="5" layer="97">HHHHH</text>
<text x="150" y="-20" size="5" layer="97" font="fixed">HHHHH</text>
<text x="210" y="-20" size="5" layer="97">Hxgy</text>
<text x="270" y="-20" size="5" layer="97" font="vector">Hxgy</text>
<text x="330" y="-20" size="5" layer="97" font="vector">H
H
H</text>
<text x="390" y="-20" size="5" layer="97">H
H
H</text>
<text x="450" y="-20" size="5" layer="97" font="vector" rot="R90">HHH</text>
<text x="30" y="-60" size="5" layer="97" font="vector" rot="R180">HHH</text>
<text x="90" y="-60" size="5" layer="97" font="vector" rot="R270">HHH</text>
<text x="150" y="-60" size="5" layer="97" font="vector" rot="SR180">HHH</text>
<text x="210" y="-60" size="5" layer="97" font="vector" rot="MR0">HHH</text>
<text x="270" y="-60" size="5" layer="97" font="vector" align="center">HHH</text>
<text x="330" y="-60" size="5" layer="97" font="vector" align="top-right">HHH</text>
<text x="390" y="-60" size="5" layer="97" align="center">HHH</text>
<text x="450" y="-60" size="5" layer="97" rot="R180">HHH</text>
<text x="30" y="-100" size="5" layer="97">iiiii</text>
<text x="90" y="-100" size="5" layer="97">WWWWW</text>
<text x="150" y="-100" size="1.778" layer="97">HHHHH</text>
<text x="210" y="-100" size="5" layer="97" font="vector">A!BCD!E</text>
<text x="270" y="-100" size="5" layer="97">HH</text>
<text x="330" y="-100" size="5" layer="97">H H</text>
<text x="390" y="-100" size="5" layer="97">H  H</text>
<text x="450" y="-100" size="5" layer="97">H,H</text>
<text x="30" y="-140" size="5" layer="97" font="vector">H H</text>
<text x="90" y="-140" size="5" layer="97" font="vector">HH</text>
<text x="150" y="-140" size="5" layer="97">A!BCD!E</text>
<text x="210" y="-140" size="5" layer="97">!RST</text>
<text x="270" y="-140" size="5" layer="97">A\!B</text>
<frame x1="242" y1="-278" x2="298" y2="-242" columns="4" rows="3" layer="94"/>
<wire x1="302" y1="-260" x2="358" y2="-260" width="0.254" layer="94" style="longdash"/>
<wire x1="362" y1="-260" x2="418" y2="-260" width="0.254" layer="94" style="shortdash"/>
<wire x1="422" y1="-260" x2="478" y2="-260" width="0.254" layer="94" style="dashdot"/>
<wire x1="2" y1="-300" x2="58" y2="-300" width="0.1" layer="94" style="longdash"/>
<wire x1="62" y1="-300" x2="118" y2="-300" width="0.6" layer="94" style="longdash"/>
<wire x1="122" y1="-300" x2="178" y2="-300" width="0.6" layer="94" style="shortdash"/>
<wire x1="182" y1="-300" x2="238" y2="-300" width="1" layer="94" style="shortdash"/>
<wire x1="242" y1="-300" x2="298" y2="-300" width="0.6" layer="94" style="dashdot"/>
<wire x1="302" y1="-300" x2="358" y2="-300" width="1" layer="94" style="dashdot"/>
<wire x1="362" y1="-300" x2="418" y2="-300" width="1" layer="94" style="longdash"/>
</plain>
<instances>
<instance part="U29" gate="G$1" x="320" y="-140" smashed="yes"/>
<instance part="U30" gate="G$1" x="380" y="-140" smashed="yes"/>
<instance part="U31" gate="G$1" x="440" y="-140" smashed="yes"/>
<instance part="U32" gate="G$1" x="20" y="-180" smashed="yes"/>
<instance part="U33" gate="G$1" x="80" y="-180" smashed="yes"/>
<instance part="U34" gate="G$1" x="140" y="-180" smashed="yes"/>
<instance part="U35" gate="G$1" x="200" y="-180" smashed="yes"/>
<instance part="U36" gate="G$1" x="260" y="-180" smashed="yes"/>
<instance part="U37" gate="G$1" x="320" y="-180" smashed="yes"/>
<instance part="U38" gate="G$1" x="380" y="-180" smashed="yes"/>
<instance part="U39" gate="G$1" x="440" y="-180" smashed="yes"/>
<instance part="U40" gate="G$1" x="20" y="-220" smashed="yes"/>
<instance part="U41" gate="G$1" x="80" y="-220" smashed="yes"/>
<instance part="U42" gate="G$1" x="140" y="-220" smashed="yes"/>
<instance part="U43" gate="G$1" x="200" y="-220" smashed="yes"/>
<instance part="U44" gate="G$1" x="260" y="-220" smashed="yes"/>
<instance part="U45" gate="G$1" x="320" y="-220" smashed="yes"/>
<instance part="U46" gate="G$1" x="380" y="-220" smashed="yes"/>
<instance part="U47" gate="G$1" x="440" y="-220" smashed="yes"/>
</instances>
<busses>
</busses>
<nets>
<net name="N1" class="0">
<segment>
<wire x1="10" y1="-260" x2="50" y2="-260" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N2" class="0">
<segment>
<junction x="90" y="-260"/>
</segment>
</net>
<net name="LABELNET" class="0">
<segment>
<label x="140" y="-260" size="1.778" layer="95"/>
</segment>
</net>
<net name="XREF" class="0">
<segment>
<label x="200" y="-260" size="1.778" layer="95" xref="yes"/>
</segment>
</net>
</nets>
</sheet>
</sheets>
</schematic>
</drawing>
<compatibility>
<note version="6.3" minversion="6.2.2" severity="warning">
Since Version 6.2.2 text objects can contain more than one line,
which will not be processed correctly with this version.
</note>
</compatibility>
</eagle>

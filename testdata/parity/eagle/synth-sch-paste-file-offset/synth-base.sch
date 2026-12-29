<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE eagle SYSTEM "eagle.dtd">
<eagle version="9.6.1">
<drawing>
<settings>
<setting alwaysvectorfont="no"/>
<setting verticaltext="up"/>
</settings>
<grid distance="0.1" unitdist="inch" unit="mm" style="lines" multiple="1" display="no" altdistance="0.01" altunitdist="inch" altunit="inch"/>
<layers>
<layer number="1" name="Top" color="4" fill="1" visible="no" active="no"/>
<layer number="2" name="Route2" color="16" fill="1" visible="no" active="no"/>
<layer number="3" name="Route3" color="17" fill="1" visible="no" active="no"/>
<layer number="4" name="Route4" color="18" fill="1" visible="no" active="no"/>
<layer number="5" name="Route5" color="19" fill="1" visible="no" active="no"/>
<layer number="6" name="Route6" color="25" fill="1" visible="no" active="no"/>
<layer number="7" name="Route7" color="26" fill="1" visible="no" active="no"/>
<layer number="8" name="Route8" color="27" fill="1" visible="no" active="no"/>
<layer number="9" name="Route9" color="28" fill="1" visible="no" active="no"/>
<layer number="10" name="Route10" color="29" fill="1" visible="no" active="no"/>
<layer number="11" name="Route11" color="30" fill="1" visible="no" active="no"/>
<layer number="12" name="Route12" color="20" fill="1" visible="no" active="no"/>
<layer number="13" name="Route13" color="21" fill="1" visible="no" active="no"/>
<layer number="14" name="Route14" color="22" fill="1" visible="no" active="no"/>
<layer number="15" name="Route15" color="23" fill="1" visible="no" active="no"/>
<layer number="16" name="Bottom" color="1" fill="1" visible="no" active="no"/>
<layer number="17" name="Pads" color="2" fill="1" visible="no" active="no"/>
<layer number="18" name="Vias" color="2" fill="1" visible="no" active="no"/>
<layer number="19" name="Unrouted" color="6" fill="1" visible="no" active="no"/>
<layer number="20" name="Dimension" color="24" fill="1" visible="no" active="no"/>
<layer number="21" name="tPlace" color="7" fill="1" visible="no" active="no"/>
<layer number="22" name="bPlace" color="7" fill="1" visible="no" active="no"/>
<layer number="23" name="tOrigins" color="15" fill="1" visible="no" active="no"/>
<layer number="24" name="bOrigins" color="15" fill="1" visible="no" active="no"/>
<layer number="25" name="tNames" color="7" fill="1" visible="no" active="no"/>
<layer number="26" name="bNames" color="7" fill="1" visible="no" active="no"/>
<layer number="27" name="tValues" color="7" fill="1" visible="no" active="no"/>
<layer number="28" name="bValues" color="7" fill="1" visible="no" active="no"/>
<layer number="29" name="tStop" color="7" fill="3" visible="no" active="no"/>
<layer number="30" name="bStop" color="7" fill="6" visible="no" active="no"/>
<layer number="31" name="tCream" color="7" fill="4" visible="no" active="no"/>
<layer number="32" name="bCream" color="7" fill="5" visible="no" active="no"/>
<layer number="33" name="tFinish" color="6" fill="3" visible="no" active="no"/>
<layer number="34" name="bFinish" color="6" fill="6" visible="no" active="no"/>
<layer number="35" name="tGlue" color="7" fill="4" visible="no" active="no"/>
<layer number="36" name="bGlue" color="7" fill="5" visible="no" active="no"/>
<layer number="37" name="tTest" color="7" fill="1" visible="no" active="no"/>
<layer number="38" name="bTest" color="7" fill="1" visible="no" active="no"/>
<layer number="39" name="tKeepout" color="4" fill="11" visible="no" active="no"/>
<layer number="40" name="bKeepout" color="1" fill="11" visible="no" active="no"/>
<layer number="41" name="tRestrict" color="4" fill="10" visible="no" active="no"/>
<layer number="42" name="bRestrict" color="1" fill="10" visible="no" active="no"/>
<layer number="43" name="vRestrict" color="2" fill="10" visible="no" active="no"/>
<layer number="44" name="Drills" color="7" fill="1" visible="no" active="no"/>
<layer number="45" name="Holes" color="7" fill="1" visible="no" active="no"/>
<layer number="46" name="Milling" color="3" fill="1" visible="no" active="no"/>
<layer number="47" name="Measures" color="7" fill="1" visible="no" active="no"/>
<layer number="48" name="Document" color="7" fill="1" visible="no" active="no"/>
<layer number="49" name="Reference" color="7" fill="1" visible="no" active="no"/>
<layer number="51" name="tDocu" color="7" fill="1" visible="no" active="no"/>
<layer number="52" name="bDocu" color="7" fill="1" visible="no" active="no"/>
<layer number="88" name="SimResults" color="9" fill="1" visible="yes" active="yes"/>
<layer number="89" name="SimProbes" color="9" fill="1" visible="yes" active="yes"/>
<layer number="90" name="Modules" color="5" fill="1" visible="yes" active="yes"/>
<layer number="91" name="Nets" color="2" fill="1" visible="yes" active="yes"/>
<layer number="92" name="Busses" color="1" fill="1" visible="yes" active="yes"/>
<layer number="93" name="Pins" color="2" fill="1" visible="no" active="yes"/>
<layer number="94" name="Symbols" color="4" fill="1" visible="yes" active="yes"/>
<layer number="95" name="Names" color="7" fill="1" visible="yes" active="yes"/>
<layer number="96" name="Values" color="7" fill="1" visible="yes" active="yes"/>
<layer number="97" name="Info" color="7" fill="1" visible="yes" active="yes"/>
<layer number="98" name="Guide" color="6" fill="1" visible="yes" active="yes"/>
</layers>
<schematic xreflabel="%F%N/%S.%C%R" xrefpart="/%S.%C%R">
<libraries>
<library name="synth-parts">
<description>Synthetic test parts (Beagle).</description>
<packages>
<package name="TERM2">
<description>Screw terminal, 2 ways, 5.08 mm</description>
<pad name="1" x="-2.54" y="0" drill="1.3" diameter="2.6"/>
<pad name="2" x="2.54" y="0" drill="1.3" diameter="2.6"/>
<wire x1="-5.08" y1="-3.8" x2="5.08" y2="-3.8" width="0.127" layer="21"/>
<wire x1="5.08" y1="-3.8" x2="5.08" y2="3.8" width="0.127" layer="21"/>
<wire x1="5.08" y1="3.8" x2="-5.08" y2="3.8" width="0.127" layer="21"/>
<wire x1="-5.08" y1="3.8" x2="-5.08" y2="-3.8" width="0.127" layer="21"/>
<text x="0" y="4.4" size="0.8" layer="25" align="center">&gt;NAME</text>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
</package>
<package name="SOD123">
<description>Two-terminal diode, SOD123</description>
<smd name="1" x="-1.7" y="0" dx="1" dy="1.2" layer="1"/>
<smd name="2" x="1.7" y="0" dx="1" dy="1.2" layer="1"/>
<wire x1="-1.35" y1="-0.8" x2="1.35" y2="-0.8" width="0.127" layer="51"/>
<wire x1="1.35" y1="-0.8" x2="1.35" y2="0.8" width="0.127" layer="51"/>
<wire x1="1.35" y1="0.8" x2="-1.35" y2="0.8" width="0.127" layer="51"/>
<wire x1="-1.35" y1="0.8" x2="-1.35" y2="-0.8" width="0.127" layer="51"/>
<wire x1="-0.6" y1="-0.8" x2="-0.6" y2="0.8" width="0.2" layer="21"/>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
<text x="0" y="1.6" size="0.8" layer="25" align="center">&gt;NAME</text>
</package>
<package name="TO220">
<description>Three-lead power package, upright</description>
<pad name="1" x="-2.54" y="0" drill="1.1" diameter="1.9"/>
<pad name="2" x="0" y="0" drill="1.1" diameter="1.9"/>
<pad name="3" x="2.54" y="0" drill="1.1" diameter="1.9"/>
<wire x1="-5.1" y1="-2.3" x2="5.1" y2="-2.3" width="0.127" layer="21"/>
<wire x1="5.1" y1="-2.3" x2="5.1" y2="2.3" width="0.127" layer="21"/>
<wire x1="5.1" y1="2.3" x2="-5.1" y2="2.3" width="0.127" layer="21"/>
<wire x1="-5.1" y1="2.3" x2="-5.1" y2="-2.3" width="0.127" layer="21"/>
<text x="0" y="3.2" size="0.8" layer="25" align="center">&gt;NAME</text>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
</package>
<package name="RADIAL2">
<description>Radial lead, 2.54 mm lead spacing</description>
<pad name="1" x="-1.27" y="0" drill="0.8" diameter="1.6" shape="square"/>
<pad name="2" x="1.27" y="0" drill="0.8" diameter="1.6"/>
<circle x="0" y="0" radius="2.6" width="0.127" layer="21"/>
<text x="0" y="3.2" size="0.8" layer="25" align="center">&gt;NAME</text>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
</package>
<package name="C0603">
<description>Two-terminal chip, 1.6 mm pad pitch</description>
<smd name="1" x="-0.8" y="0" dx="0.9" dy="0.9" layer="1"/>
<smd name="2" x="0.8" y="0" dx="0.9" dy="0.9" layer="1"/>
<wire x1="-0.8" y1="-0.4" x2="0.8" y2="-0.4" width="0.127" layer="51"/>
<wire x1="0.8" y1="-0.4" x2="0.8" y2="0.4" width="0.127" layer="51"/>
<wire x1="0.8" y1="0.4" x2="-0.8" y2="0.4" width="0.127" layer="51"/>
<wire x1="-0.8" y1="0.4" x2="-0.8" y2="-0.4" width="0.127" layer="51"/>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
<text x="0" y="1.6" size="0.8" layer="25" align="center">&gt;NAME</text>
</package>
<package name="C0805">
<description>Two-terminal chip, 1.9 mm pad pitch</description>
<smd name="1" x="-0.95" y="0" dx="1.1" dy="1.4" layer="1"/>
<smd name="2" x="0.95" y="0" dx="1.1" dy="1.4" layer="1"/>
<wire x1="-1" y1="-0.625" x2="1" y2="-0.625" width="0.127" layer="51"/>
<wire x1="1" y1="-0.625" x2="1" y2="0.625" width="0.127" layer="51"/>
<wire x1="1" y1="0.625" x2="-1" y2="0.625" width="0.127" layer="51"/>
<wire x1="-1" y1="0.625" x2="-1" y2="-0.625" width="0.127" layer="51"/>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
<text x="0" y="1.6" size="0.8" layer="25" align="center">&gt;NAME</text>
</package>
<package name="C1206">
<description>Two-terminal chip, 3 mm pad pitch</description>
<smd name="1" x="-1.5" y="0" dx="1.2" dy="1.8" layer="1"/>
<smd name="2" x="1.5" y="0" dx="1.2" dy="1.8" layer="1"/>
<wire x1="-1.6" y1="-0.8" x2="1.6" y2="-0.8" width="0.127" layer="51"/>
<wire x1="1.6" y1="-0.8" x2="1.6" y2="0.8" width="0.127" layer="51"/>
<wire x1="1.6" y1="0.8" x2="-1.6" y2="0.8" width="0.127" layer="51"/>
<wire x1="-1.6" y1="0.8" x2="-1.6" y2="-0.8" width="0.127" layer="51"/>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
<text x="0" y="1.6" size="0.8" layer="25" align="center">&gt;NAME</text>
</package>
<package name="SO16">
<description>Small outline, 16 leads, 1.27 mm</description>
<smd name="1" x="-4.445" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="2" x="-3.175" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="3" x="-1.905" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="4" x="-0.635" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="5" x="0.635" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="6" x="1.905" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="7" x="3.175" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="8" x="4.445" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="9" x="4.445" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="10" x="3.175" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="11" x="1.905" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="12" x="0.635" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="13" x="-0.635" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="14" x="-1.905" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="15" x="-3.175" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="16" x="-4.445" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<wire x1="-5.045" y1="-1.65" x2="5.045" y2="-1.65" width="0.127" layer="21"/>
<wire x1="5.045" y1="-1.65" x2="5.045" y2="1.65" width="0.127" layer="21"/>
<wire x1="5.045" y1="1.65" x2="-5.045" y2="1.65" width="0.127" layer="21"/>
<wire x1="-5.045" y1="1.65" x2="-5.045" y2="-1.65" width="0.127" layer="21"/>
<circle x="-4.445" y="-1.35" radius="0.2" width="0.2" layer="21"/>
<text x="0" y="4.05" size="0.8" layer="25" align="center">&gt;NAME</text>
<text x="0" y="-4.3" size="0.8" layer="27" align="center">&gt;VALUE</text>
</package>
<package name="R0603">
<description>Two-terminal chip, 1.6 mm pad pitch</description>
<smd name="1" x="-0.8" y="0" dx="0.9" dy="0.9" layer="1"/>
<smd name="2" x="0.8" y="0" dx="0.9" dy="0.9" layer="1"/>
<wire x1="-0.8" y1="-0.4" x2="0.8" y2="-0.4" width="0.127" layer="51"/>
<wire x1="0.8" y1="-0.4" x2="0.8" y2="0.4" width="0.127" layer="51"/>
<wire x1="0.8" y1="0.4" x2="-0.8" y2="0.4" width="0.127" layer="51"/>
<wire x1="-0.8" y1="0.4" x2="-0.8" y2="-0.4" width="0.127" layer="51"/>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
<text x="0" y="1.6" size="0.8" layer="25" align="center">&gt;NAME</text>
</package>
<package name="R0402">
<description>Two-terminal chip, 1 mm pad pitch</description>
<smd name="1" x="-0.5" y="0" dx="0.6" dy="0.6" layer="1"/>
<smd name="2" x="0.5" y="0" dx="0.6" dy="0.6" layer="1"/>
<wire x1="-0.5" y1="-0.25" x2="0.5" y2="-0.25" width="0.127" layer="51"/>
<wire x1="0.5" y1="-0.25" x2="0.5" y2="0.25" width="0.127" layer="51"/>
<wire x1="0.5" y1="0.25" x2="-0.5" y2="0.25" width="0.127" layer="51"/>
<wire x1="-0.5" y1="0.25" x2="-0.5" y2="-0.25" width="0.127" layer="51"/>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
<text x="0" y="1.6" size="0.8" layer="25" align="center">&gt;NAME</text>
</package>
<package name="AXIAL10">
<description>Axial lead, 10.16 mm lead spacing</description>
<pad name="1" x="-5.08" y="0" drill="0.8" diameter="1.6"/>
<pad name="2" x="5.08" y="0" drill="0.8" diameter="1.6"/>
<wire x1="-3.38" y1="-1.2" x2="3.38" y2="-1.2" width="0.127" layer="21"/>
<wire x1="3.38" y1="-1.2" x2="3.38" y2="1.2" width="0.127" layer="21"/>
<wire x1="3.38" y1="1.2" x2="-3.38" y2="1.2" width="0.127" layer="21"/>
<wire x1="-3.38" y1="1.2" x2="-3.38" y2="-1.2" width="0.127" layer="21"/>
<text x="0" y="1.8" size="0.8" layer="25" align="center">&gt;NAME</text>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
</package>
<package name="DIL14">
<description>Dual in-line, 14 pins, 7.62 mm rows</description>
<pad name="1" x="-7.62" y="-3.81" drill="0.8" diameter="1.6" shape="square"/>
<pad name="2" x="-5.08" y="-3.81" drill="0.8" diameter="1.6"/>
<pad name="3" x="-2.54" y="-3.81" drill="0.8" diameter="1.6"/>
<pad name="4" x="0" y="-3.81" drill="0.8" diameter="1.6"/>
<pad name="5" x="2.54" y="-3.81" drill="0.8" diameter="1.6"/>
<pad name="6" x="5.08" y="-3.81" drill="0.8" diameter="1.6"/>
<pad name="7" x="7.62" y="-3.81" drill="0.8" diameter="1.6"/>
<pad name="8" x="7.62" y="3.81" drill="0.8" diameter="1.6"/>
<pad name="9" x="5.08" y="3.81" drill="0.8" diameter="1.6"/>
<pad name="10" x="2.54" y="3.81" drill="0.8" diameter="1.6"/>
<pad name="11" x="0" y="3.81" drill="0.8" diameter="1.6"/>
<pad name="12" x="-2.54" y="3.81" drill="0.8" diameter="1.6"/>
<pad name="13" x="-5.08" y="3.81" drill="0.8" diameter="1.6"/>
<pad name="14" x="-7.62" y="3.81" drill="0.8" diameter="1.6"/>
<wire x1="-8.89" y1="-2.61" x2="8.89" y2="-2.61" width="0.127" layer="21"/>
<wire x1="8.89" y1="-2.61" x2="8.89" y2="2.61" width="0.127" layer="21"/>
<wire x1="8.89" y1="2.61" x2="-8.89" y2="2.61" width="0.127" layer="21"/>
<wire x1="-8.89" y1="2.61" x2="-8.89" y2="-2.61" width="0.127" layer="21"/>
<text x="0" y="5.01" size="0.8" layer="25" align="center">&gt;NAME</text>
<text x="0" y="-5.41" size="0.8" layer="27" align="center">&gt;VALUE</text>
</package>
<package name="SO14">
<description>Small outline, 14 leads, 1.27 mm</description>
<smd name="1" x="-3.81" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="2" x="-2.54" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="3" x="-1.27" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="4" x="0" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="5" x="1.27" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="6" x="2.54" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="7" x="3.81" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="8" x="3.81" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="9" x="2.54" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="10" x="1.27" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="11" x="0" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="12" x="-1.27" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="13" x="-2.54" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="14" x="-3.81" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<wire x1="-4.41" y1="-1.65" x2="4.41" y2="-1.65" width="0.127" layer="21"/>
<wire x1="4.41" y1="-1.65" x2="4.41" y2="1.65" width="0.127" layer="21"/>
<wire x1="4.41" y1="1.65" x2="-4.41" y2="1.65" width="0.127" layer="21"/>
<wire x1="-4.41" y1="1.65" x2="-4.41" y2="-1.65" width="0.127" layer="21"/>
<circle x="-3.81" y="-1.35" radius="0.2" width="0.2" layer="21"/>
<text x="0" y="4.05" size="0.8" layer="25" align="center">&gt;NAME</text>
<text x="0" y="-4.3" size="0.8" layer="27" align="center">&gt;VALUE</text>
</package>
<package name="SOT23">
<description>Small outline transistor, 3 leads</description>
<smd name="1" x="-0.95" y="-1.1" dx="0.6" dy="0.9" layer="1"/>
<smd name="2" x="0.95" y="-1.1" dx="0.6" dy="0.9" layer="1"/>
<smd name="3" x="0" y="1.1" dx="0.6" dy="0.9" layer="1"/>
<wire x1="-1.45" y1="-0.75" x2="1.45" y2="-0.75" width="0.127" layer="51"/>
<wire x1="1.45" y1="-0.75" x2="1.45" y2="0.75" width="0.127" layer="51"/>
<wire x1="1.45" y1="0.75" x2="-1.45" y2="0.75" width="0.127" layer="51"/>
<wire x1="-1.45" y1="0.75" x2="-1.45" y2="-0.75" width="0.127" layer="51"/>
<text x="0" y="-2.7" size="0.8" layer="27" align="center">&gt;VALUE</text>
<text x="0" y="2.7" size="0.8" layer="25" align="center">&gt;NAME</text>
</package>
<package name="LED0603">
<description>Two-terminal chip, 1.6 mm pad pitch</description>
<smd name="1" x="-0.8" y="0" dx="0.9" dy="0.9" layer="1"/>
<smd name="2" x="0.8" y="0" dx="0.9" dy="0.9" layer="1"/>
<wire x1="-0.8" y1="-0.4" x2="0.8" y2="-0.4" width="0.127" layer="51"/>
<wire x1="0.8" y1="-0.4" x2="0.8" y2="0.4" width="0.127" layer="51"/>
<wire x1="0.8" y1="0.4" x2="-0.8" y2="0.4" width="0.127" layer="51"/>
<wire x1="-0.8" y1="0.4" x2="-0.8" y2="-0.4" width="0.127" layer="51"/>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
<text x="0" y="1.6" size="0.8" layer="25" align="center">&gt;NAME</text>
</package>
<package name="HDR2X10">
<description>Pin header, 2x10, 2.54 mm</description>
<pad name="1" x="-11.43" y="-1.27" drill="1" diameter="1.7" shape="square"/>
<pad name="2" x="-11.43" y="1.27" drill="1" diameter="1.7"/>
<pad name="3" x="-8.89" y="-1.27" drill="1" diameter="1.7"/>
<pad name="4" x="-8.89" y="1.27" drill="1" diameter="1.7"/>
<pad name="5" x="-6.35" y="-1.27" drill="1" diameter="1.7"/>
<pad name="6" x="-6.35" y="1.27" drill="1" diameter="1.7"/>
<pad name="7" x="-3.81" y="-1.27" drill="1" diameter="1.7"/>
<pad name="8" x="-3.81" y="1.27" drill="1" diameter="1.7"/>
<pad name="9" x="-1.27" y="-1.27" drill="1" diameter="1.7"/>
<pad name="10" x="-1.27" y="1.27" drill="1" diameter="1.7"/>
<pad name="11" x="1.27" y="-1.27" drill="1" diameter="1.7"/>
<pad name="12" x="1.27" y="1.27" drill="1" diameter="1.7"/>
<pad name="13" x="3.81" y="-1.27" drill="1" diameter="1.7"/>
<pad name="14" x="3.81" y="1.27" drill="1" diameter="1.7"/>
<pad name="15" x="6.35" y="-1.27" drill="1" diameter="1.7"/>
<pad name="16" x="6.35" y="1.27" drill="1" diameter="1.7"/>
<pad name="17" x="8.89" y="-1.27" drill="1" diameter="1.7"/>
<pad name="18" x="8.89" y="1.27" drill="1" diameter="1.7"/>
<pad name="19" x="11.43" y="-1.27" drill="1" diameter="1.7"/>
<pad name="20" x="11.43" y="1.27" drill="1" diameter="1.7"/>
<wire x1="-12.7" y1="-2.54" x2="12.7" y2="-2.54" width="0.127" layer="21"/>
<wire x1="12.7" y1="-2.54" x2="12.7" y2="2.54" width="0.127" layer="21"/>
<wire x1="12.7" y1="2.54" x2="-12.7" y2="2.54" width="0.127" layer="21"/>
<wire x1="-12.7" y1="2.54" x2="-12.7" y2="-2.54" width="0.127" layer="21"/>
<text x="0" y="3.34" size="0.8" layer="25" align="center">&gt;NAME</text>
<text x="0" y="-2.87" size="0.8" layer="27" align="center">&gt;VALUE</text>
</package>
<package name="HDR1X6">
<description>Pin header, 1x6, 2.54 mm</description>
<pad name="1" x="-6.35" y="0" drill="1" diameter="1.7" shape="square"/>
<pad name="2" x="-3.81" y="0" drill="1" diameter="1.7"/>
<pad name="3" x="-1.27" y="0" drill="1" diameter="1.7"/>
<pad name="4" x="1.27" y="0" drill="1" diameter="1.7"/>
<pad name="5" x="3.81" y="0" drill="1" diameter="1.7"/>
<pad name="6" x="6.35" y="0" drill="1" diameter="1.7"/>
<wire x1="-7.62" y1="-1.27" x2="7.62" y2="-1.27" width="0.127" layer="21"/>
<wire x1="7.62" y1="-1.27" x2="7.62" y2="1.27" width="0.127" layer="21"/>
<wire x1="7.62" y1="1.27" x2="-7.62" y2="1.27" width="0.127" layer="21"/>
<wire x1="-7.62" y1="1.27" x2="-7.62" y2="-1.27" width="0.127" layer="21"/>
<text x="0" y="2.07" size="0.8" layer="25" align="center">&gt;NAME</text>
<text x="0" y="-1.6" size="0.8" layer="27" align="center">&gt;VALUE</text>
</package>
<package name="SO8">
<description>Small outline, 8 leads, 1.27 mm</description>
<smd name="1" x="-1.905" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="2" x="-0.635" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="3" x="0.635" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="4" x="1.905" y="-2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="5" x="1.905" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="6" x="0.635" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="7" x="-0.635" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<smd name="8" x="-1.905" y="2.7" dx="0.6" dy="1.5" layer="1"/>
<wire x1="-2.505" y1="-1.65" x2="2.505" y2="-1.65" width="0.127" layer="21"/>
<wire x1="2.505" y1="-1.65" x2="2.505" y2="1.65" width="0.127" layer="21"/>
<wire x1="2.505" y1="1.65" x2="-2.505" y2="1.65" width="0.127" layer="21"/>
<wire x1="-2.505" y1="1.65" x2="-2.505" y2="-1.65" width="0.127" layer="21"/>
<circle x="-1.905" y="-1.35" radius="0.2" width="0.2" layer="21"/>
<text x="0" y="4.05" size="0.8" layer="25" align="center">&gt;NAME</text>
<text x="0" y="-4.3" size="0.8" layer="27" align="center">&gt;VALUE</text>
</package>
<package name="MH3">
<description>Mounting hole, 3.2 mm</description>
<hole x="0" y="0" drill="3.2"/>
</package>
</packages>
<symbols>
<symbol name="FRAME-A4">
<frame x1="0" y1="0" x2="279.4" y2="190.5" columns="6" rows="4" layer="94"/>
<wire x1="177.8" y1="0" x2="177.8" y2="20.32" width="0.1016" layer="94"/>
<wire x1="177.8" y1="20.32" x2="279.4" y2="20.32" width="0.1016" layer="94"/>
<wire x1="177.8" y1="10.16" x2="279.4" y2="10.16" width="0.1016" layer="94"/>
<text x="180.34" y="12.7" size="2.54" layer="94">&gt;DRAWING_NAME</text>
<text x="180.34" y="2.54" size="2.54" layer="94">&gt;SHEET</text>
<text x="228.6" y="2.54" size="2.54" layer="94">&gt;LAST_DATE_TIME</text>
</symbol>
<symbol name="CONN2">
<wire x1="-2.54" y1="-2.54" x2="2.54" y2="-2.54" width="0.4064" layer="94"/>
<wire x1="2.54" y1="-2.54" x2="2.54" y2="5.08" width="0.4064" layer="94"/>
<wire x1="2.54" y1="5.08" x2="-2.54" y2="5.08" width="0.4064" layer="94"/>
<wire x1="-2.54" y1="5.08" x2="-2.54" y2="-2.54" width="0.4064" layer="94"/>
<text x="-2.54" y="5.715" size="1.778" layer="95">&gt;NAME</text>
<text x="-2.54" y="-5.08" size="1.778" layer="96">&gt;VALUE</text>
<pin name="1" x="-7.62" y="2.54" visible="pad" length="middle" direction="pas"/>
<pin name="2" x="-7.62" y="0" visible="pad" length="middle" direction="pas"/>
</symbol>
<symbol name="D">
<wire x1="-1.27" y1="-1.27" x2="1.27" y2="0" width="0.254" layer="94"/>
<wire x1="1.27" y1="0" x2="-1.27" y2="1.27" width="0.254" layer="94"/>
<wire x1="-1.27" y1="1.27" x2="-1.27" y2="-1.27" width="0.254" layer="94"/>
<wire x1="1.27" y1="-1.27" x2="1.27" y2="1.27" width="0.254" layer="94"/>
<text x="-2.54" y="1.905" size="1.778" layer="95">&gt;NAME</text>
<text x="-2.54" y="-3.81" size="1.778" layer="96">&gt;VALUE</text>
<pin name="A" x="-2.54" y="0" visible="off" length="point" direction="pas"/>
<pin name="C" x="2.54" y="0" visible="off" length="point" direction="pas" rot="R180"/>
</symbol>
<symbol name="REG">
<wire x1="-5.08" y1="-2.54" x2="5.08" y2="-2.54" width="0.4064" layer="94"/>
<wire x1="5.08" y1="-2.54" x2="5.08" y2="2.54" width="0.4064" layer="94"/>
<wire x1="5.08" y1="2.54" x2="-5.08" y2="2.54" width="0.4064" layer="94"/>
<wire x1="-5.08" y1="2.54" x2="-5.08" y2="-2.54" width="0.4064" layer="94"/>
<text x="-5.08" y="3.175" size="1.778" layer="95">&gt;NAME</text>
<text x="-5.08" y="-5.715" size="1.778" layer="96">&gt;VALUE</text>
<pin name="IN" x="-7.62" y="0" visible="pin" length="short" direction="pwr"/>
<pin name="OUT" x="7.62" y="0" visible="pin" length="short" direction="pwr" rot="R180"/>
<pin name="GND" x="0" y="-5.08" visible="pin" length="short" direction="pwr" rot="R90"/>
</symbol>
<symbol name="CPOL">
<wire x1="-0.635" y1="-1.524" x2="-0.635" y2="1.524" width="0.254" layer="94"/>
<wire x1="0.635" y1="-1.524" x2="0.635" y2="1.524" width="0.6" layer="94"/>
<text x="-2.2" y="0.6" size="1.27" layer="94">+</text>
<text x="-2.54" y="2.159" size="1.778" layer="95">&gt;NAME</text>
<text x="-2.54" y="-3.81" size="1.778" layer="96">&gt;VALUE</text>
<pin name="+" x="-2.54" y="0" visible="off" length="point" direction="pas"/>
<pin name="-" x="2.54" y="0" visible="off" length="point" direction="pas" rot="R180"/>
</symbol>
<symbol name="C">
<wire x1="-0.635" y1="-1.524" x2="-0.635" y2="1.524" width="0.254" layer="94"/>
<wire x1="0.635" y1="-1.524" x2="0.635" y2="1.524" width="0.254" layer="94"/>
<text x="-2.54" y="2.159" size="1.778" layer="95">&gt;NAME</text>
<text x="-2.54" y="-3.81" size="1.778" layer="96">&gt;VALUE</text>
<pin name="1" x="-2.54" y="0" visible="off" length="point" direction="pas" swaplevel="1"/>
<pin name="2" x="2.54" y="0" visible="off" length="point" direction="pas" swaplevel="1" rot="R180"/>
</symbol>
<symbol name="L">
<wire x1="-2.54" y1="0" x2="-1.27" y2="0" width="0.254" layer="94" curve="-180"/>
<wire x1="-1.27" y1="0" x2="0" y2="0" width="0.254" layer="94" curve="-180"/>
<wire x1="0" y1="0" x2="1.27" y2="0" width="0.254" layer="94" curve="-180"/>
<wire x1="1.27" y1="0" x2="2.54" y2="0" width="0.254" layer="94" curve="-180"/>
<text x="-3.81" y="1.4986" size="1.778" layer="95">&gt;NAME</text>
<text x="-3.81" y="-3.302" size="1.778" layer="96">&gt;VALUE</text>
<pin name="1" x="-5.08" y="0" visible="off" length="short" direction="pas" swaplevel="1"/>
<pin name="2" x="5.08" y="0" visible="off" length="short" direction="pas" swaplevel="1" rot="R180"/>
</symbol>
<symbol name="CTRL16">
<wire x1="-7.62" y1="-10.16" x2="7.62" y2="-10.16" width="0.4064" layer="94"/>
<wire x1="7.62" y1="-10.16" x2="7.62" y2="12.7" width="0.4064" layer="94"/>
<wire x1="7.62" y1="12.7" x2="-7.62" y2="12.7" width="0.4064" layer="94"/>
<wire x1="-7.62" y1="12.7" x2="-7.62" y2="-10.16" width="0.4064" layer="94"/>
<text x="-7.62" y="13.335" size="1.778" layer="95">&gt;NAME</text>
<text x="-7.62" y="-12.7" size="1.778" layer="96">&gt;VALUE</text>
<pin name="VDD" x="-12.7" y="10.16" visible="pin" length="short" direction="pwr"/>
<pin name="RST" x="-12.7" y="7.62" visible="pin" length="short" direction="in"/>
<pin name="CLK" x="-12.7" y="5.08" visible="pin" length="short" direction="in"/>
<pin name="A0" x="-12.7" y="2.54" visible="pin" length="short" direction="in"/>
<pin name="A1" x="-12.7" y="0" visible="pin" length="short" direction="in"/>
<pin name="A2" x="-12.7" y="-2.54" visible="pin" length="short" direction="in"/>
<pin name="A3" x="-12.7" y="-5.08" visible="pin" length="short"/>
<pin name="VSS" x="-12.7" y="-7.62" visible="pin" length="short" direction="pwr"/>
<pin name="P0" x="12.7" y="10.16" visible="pin" length="short" rot="R180"/>
<pin name="P1" x="12.7" y="7.62" visible="pin" length="short" rot="R180"/>
<pin name="P2" x="12.7" y="5.08" visible="pin" length="short" rot="R180"/>
<pin name="P3" x="12.7" y="2.54" visible="pin" length="short" rot="R180"/>
<pin name="P4" x="12.7" y="0" visible="pin" length="short" rot="R180"/>
<pin name="P5" x="12.7" y="-2.54" visible="pin" length="short" rot="R180"/>
<pin name="P6" x="12.7" y="-5.08" visible="pin" length="short" rot="R180"/>
<pin name="P7" x="12.7" y="-7.62" visible="pin" length="short" rot="R180"/>
</symbol>
<symbol name="R">
<wire x1="-2.54" y1="-0.889" x2="2.54" y2="-0.889" width="0.254" layer="94"/>
<wire x1="2.54" y1="-0.889" x2="2.54" y2="0.889" width="0.254" layer="94"/>
<wire x1="2.54" y1="0.889" x2="-2.54" y2="0.889" width="0.254" layer="94"/>
<wire x1="-2.54" y1="0.889" x2="-2.54" y2="-0.889" width="0.254" layer="94"/>
<text x="-3.81" y="1.4986" size="1.778" layer="95">&gt;NAME</text>
<text x="-3.81" y="-3.302" size="1.778" layer="96">&gt;VALUE</text>
<pin name="1" x="-5.08" y="0" visible="off" length="short" direction="pas" swaplevel="1"/>
<pin name="2" x="5.08" y="0" visible="off" length="short" direction="pas" swaplevel="1" rot="R180"/>
</symbol>
<symbol name="NAND">
<wire x1="-5.08" y1="5.08" x2="0" y2="5.08" width="0.4064" layer="94"/>
<wire x1="0" y1="5.08" x2="0" y2="-5.08" width="0.4064" layer="94" curve="-180"/>
<wire x1="0" y1="-5.08" x2="-5.08" y2="-5.08" width="0.4064" layer="94"/>
<wire x1="-5.08" y1="-5.08" x2="-5.08" y2="5.08" width="0.4064" layer="94"/>
<text x="-5.08" y="5.715" size="1.778" layer="95">&gt;NAME</text>
<text x="-5.08" y="-7.62" size="1.778" layer="96">&gt;VALUE</text>
<pin name="I0" x="-10.16" y="2.54" visible="pad" length="middle" direction="in" swaplevel="1"/>
<pin name="I1" x="-10.16" y="-2.54" visible="pad" length="middle" direction="in" swaplevel="1"/>
<pin name="O" x="10.16" y="0" visible="pad" length="middle" direction="out" function="dot" rot="R180"/>
</symbol>
<symbol name="PWR2">
<text x="-1.27" y="-1.27" size="1.778" layer="95">&gt;NAME</text>
<pin name="VCC" x="0" y="7.62" visible="pad" length="middle" direction="pwr" rot="R270"/>
<pin name="GND" x="0" y="-7.62" visible="pad" length="middle" direction="pwr" rot="R90"/>
</symbol>
<symbol name="NPN">
<wire x1="-0.254" y1="-2.54" x2="-0.254" y2="2.54" width="0.4" layer="94"/>
<wire x1="-0.254" y1="1" x2="2.54" y2="2.54" width="0.254" layer="94"/>
<wire x1="-0.254" y1="-1" x2="2.54" y2="-2.54" width="0.254" layer="94"/>
<wire x1="1.6" y1="-2.4" x2="2.54" y2="-2.54" width="0.254" layer="94"/>
<wire x1="2.54" y1="-2.54" x2="2.2" y2="-1.6" width="0.254" layer="94"/>
<text x="3.81" y="0.635" size="1.778" layer="95">&gt;NAME</text>
<text x="3.81" y="-1.905" size="1.778" layer="96">&gt;VALUE</text>
<pin name="B" x="-2.54" y="0" visible="off" length="point" direction="in"/>
<pin name="C" x="2.54" y="5.08" visible="off" length="short" direction="pas" rot="R270"/>
<pin name="E" x="2.54" y="-5.08" visible="off" length="short" direction="pas" rot="R90"/>
</symbol>
<symbol name="LED">
<wire x1="-1.27" y1="-1.27" x2="1.27" y2="0" width="0.254" layer="94"/>
<wire x1="1.27" y1="0" x2="-1.27" y2="1.27" width="0.254" layer="94"/>
<wire x1="-1.27" y1="1.27" x2="-1.27" y2="-1.27" width="0.254" layer="94"/>
<wire x1="1.27" y1="-1.27" x2="1.27" y2="1.27" width="0.254" layer="94"/>
<wire x1="0" y1="1.6" x2="0.8" y2="2.6" width="0.254" layer="94"/>
<wire x1="0.9" y1="1.6" x2="1.7" y2="2.6" width="0.254" layer="94"/>
<text x="-2.54" y="3.175" size="1.778" layer="95">&gt;NAME</text>
<text x="-2.54" y="-3.81" size="1.778" layer="96">&gt;VALUE</text>
<pin name="A" x="-2.54" y="0" visible="off" length="point" direction="pas"/>
<pin name="C" x="2.54" y="0" visible="off" length="point" direction="pas" rot="R180"/>
</symbol>
<symbol name="NMOS">
<wire x1="-1.27" y1="-2" x2="-1.27" y2="2" width="0.3" layer="94"/>
<wire x1="-0.635" y1="-2.54" x2="-0.635" y2="-1.27" width="0.254" layer="94"/>
<wire x1="-0.635" y1="-0.635" x2="-0.635" y2="0.635" width="0.254" layer="94"/>
<wire x1="-0.635" y1="1.27" x2="-0.635" y2="2.54" width="0.254" layer="94"/>
<wire x1="-0.635" y1="1.9" x2="2.54" y2="1.9" width="0.254" layer="94"/>
<wire x1="2.54" y1="1.9" x2="2.54" y2="2.54" width="0.254" layer="94"/>
<wire x1="-0.635" y1="-1.9" x2="2.54" y2="-1.9" width="0.254" layer="94"/>
<wire x1="2.54" y1="-1.9" x2="2.54" y2="-2.54" width="0.254" layer="94"/>
<wire x1="-0.635" y1="0" x2="2.54" y2="0" width="0.254" layer="94"/>
<wire x1="2.54" y1="0" x2="2.54" y2="-1.9" width="0.254" layer="94"/>
<wire x1="-2.54" y1="0" x2="-1.27" y2="0" width="0.254" layer="94"/>
<text x="3.81" y="0.635" size="1.778" layer="95">&gt;NAME</text>
<text x="3.81" y="-1.905" size="1.778" layer="96">&gt;VALUE</text>
<pin name="G" x="-2.54" y="0" visible="off" length="point" direction="in"/>
<pin name="D" x="2.54" y="5.08" visible="off" length="short" direction="pas" rot="R270"/>
<pin name="S" x="2.54" y="-5.08" visible="off" length="short" direction="pas" rot="R90"/>
</symbol>
<symbol name="CONN20">
<wire x1="-5.08" y1="-15.24" x2="5.08" y2="-15.24" width="0.4064" layer="94"/>
<wire x1="5.08" y1="-15.24" x2="5.08" y2="12.7" width="0.4064" layer="94"/>
<wire x1="5.08" y1="12.7" x2="-5.08" y2="12.7" width="0.4064" layer="94"/>
<wire x1="-5.08" y1="12.7" x2="-5.08" y2="-15.24" width="0.4064" layer="94"/>
<text x="-5.08" y="13.335" size="1.778" layer="95">&gt;NAME</text>
<text x="-5.08" y="-17.78" size="1.778" layer="96">&gt;VALUE</text>
<pin name="1" x="-10.16" y="10.16" visible="pad" length="middle" direction="pas"/>
<pin name="2" x="10.16" y="10.16" visible="pad" length="middle" direction="pas" rot="R180"/>
<pin name="3" x="-10.16" y="7.62" visible="pad" length="middle" direction="pas"/>
<pin name="4" x="10.16" y="7.62" visible="pad" length="middle" direction="pas" rot="R180"/>
<pin name="5" x="-10.16" y="5.08" visible="pad" length="middle" direction="pas"/>
<pin name="6" x="10.16" y="5.08" visible="pad" length="middle" direction="pas" rot="R180"/>
<pin name="7" x="-10.16" y="2.54" visible="pad" length="middle" direction="pas"/>
<pin name="8" x="10.16" y="2.54" visible="pad" length="middle" direction="pas" rot="R180"/>
<pin name="9" x="-10.16" y="0" visible="pad" length="middle" direction="pas"/>
<pin name="10" x="10.16" y="0" visible="pad" length="middle" direction="pas" rot="R180"/>
<pin name="11" x="-10.16" y="-2.54" visible="pad" length="middle" direction="pas"/>
<pin name="12" x="10.16" y="-2.54" visible="pad" length="middle" direction="pas" rot="R180"/>
<pin name="13" x="-10.16" y="-5.08" visible="pad" length="middle" direction="pas"/>
<pin name="14" x="10.16" y="-5.08" visible="pad" length="middle" direction="pas" rot="R180"/>
<pin name="15" x="-10.16" y="-7.62" visible="pad" length="middle" direction="pas"/>
<pin name="16" x="10.16" y="-7.62" visible="pad" length="middle" direction="pas" rot="R180"/>
<pin name="17" x="-10.16" y="-10.16" visible="pad" length="middle" direction="pas"/>
<pin name="18" x="10.16" y="-10.16" visible="pad" length="middle" direction="pas" rot="R180"/>
<pin name="19" x="-10.16" y="-12.7" visible="pad" length="middle" direction="pas"/>
<pin name="20" x="10.16" y="-12.7" visible="pad" length="middle" direction="pas" rot="R180"/>
</symbol>
<symbol name="CONN6">
<wire x1="-2.54" y1="-7.62" x2="2.54" y2="-7.62" width="0.4064" layer="94"/>
<wire x1="2.54" y1="-7.62" x2="2.54" y2="10.16" width="0.4064" layer="94"/>
<wire x1="2.54" y1="10.16" x2="-2.54" y2="10.16" width="0.4064" layer="94"/>
<wire x1="-2.54" y1="10.16" x2="-2.54" y2="-7.62" width="0.4064" layer="94"/>
<text x="-2.54" y="10.795" size="1.778" layer="95">&gt;NAME</text>
<text x="-2.54" y="-10.16" size="1.778" layer="96">&gt;VALUE</text>
<pin name="1" x="-7.62" y="7.62" visible="pad" length="middle" direction="pas"/>
<pin name="2" x="-7.62" y="5.08" visible="pad" length="middle" direction="pas"/>
<pin name="3" x="-7.62" y="2.54" visible="pad" length="middle" direction="pas"/>
<pin name="4" x="-7.62" y="0" visible="pad" length="middle" direction="pas"/>
<pin name="5" x="-7.62" y="-2.54" visible="pad" length="middle" direction="pas"/>
<pin name="6" x="-7.62" y="-5.08" visible="pad" length="middle" direction="pas"/>
</symbol>
<symbol name="EXP6">
<wire x1="-2.54" y1="-7.62" x2="2.54" y2="-7.62" width="0.4064" layer="94"/>
<wire x1="2.54" y1="-7.62" x2="2.54" y2="10.16" width="0.4064" layer="94"/>
<wire x1="2.54" y1="10.16" x2="-2.54" y2="10.16" width="0.4064" layer="94"/>
<wire x1="-2.54" y1="10.16" x2="-2.54" y2="-7.62" width="0.4064" layer="94"/>
<text x="-2.54" y="10.795" size="1.778" layer="95">&gt;NAME</text>
<text x="-2.54" y="-10.16" size="1.778" layer="96">&gt;VALUE</text>
<pin name="+V" x="-7.62" y="7.62" visible="pin" length="middle" direction="pwr"/>
<pin name="IO1" x="-7.62" y="5.08" visible="pin" length="middle"/>
<pin name="IO2" x="-7.62" y="2.54" visible="pin" length="middle"/>
<pin name="IO3" x="-7.62" y="0" visible="pin" length="middle"/>
<pin name="IO4" x="-7.62" y="-2.54" visible="pin" length="middle"/>
<pin name="GND" x="-7.62" y="-5.08" visible="pin" length="middle" direction="pwr"/>
</symbol>
<symbol name="OPAMP">
<wire x1="-5.08" y1="5.08" x2="5.08" y2="0" width="0.4064" layer="94"/>
<wire x1="5.08" y1="0" x2="-5.08" y2="-5.08" width="0.4064" layer="94"/>
<wire x1="-5.08" y1="-5.08" x2="-5.08" y2="5.08" width="0.4064" layer="94"/>
<text x="-4.2" y="1.6" size="1.27" layer="94">+</text>
<text x="-4.2" y="-2.8" size="1.27" layer="94">-</text>
<text x="2.54" y="3.81" size="1.778" layer="95">&gt;NAME</text>
<text x="2.54" y="-5.08" size="1.778" layer="96">&gt;VALUE</text>
<pin name="+IN" x="-7.62" y="2.54" visible="pad" length="short" direction="in"/>
<pin name="-IN" x="-7.62" y="-2.54" visible="pad" length="short" direction="in"/>
<pin name="OUT" x="7.62" y="0" visible="pad" length="short" direction="out" rot="R180"/>
</symbol>
<symbol name="MH">
<circle x="0" y="0" radius="1.6" width="0.254" layer="94"/>
<text x="-2.54" y="2.54" size="1.778" layer="95">&gt;NAME</text>
</symbol>
<symbol name="GND">
<wire x1="-1.905" y1="0" x2="1.905" y2="0" width="0.254" layer="94"/>
<text x="-2.54" y="-2.54" size="1.778" layer="96">&gt;VALUE</text>
<pin name="GND" x="0" y="2.54" visible="off" length="short" direction="sup" rot="R270"/>
</symbol>
<symbol name="VCC">
<wire x1="-1.27" y1="0" x2="0" y2="1.27" width="0.254" layer="94"/>
<wire x1="0" y1="1.27" x2="1.27" y2="0" width="0.254" layer="94"/>
<text x="-1.905" y="1.905" size="1.778" layer="96">&gt;VALUE</text>
<pin name="VCC" x="0" y="-2.54" visible="off" length="short" direction="sup" rot="R90"/>
</symbol>
<symbol name="+3V3">
<wire x1="-1.27" y1="0" x2="0" y2="1.27" width="0.254" layer="94"/>
<wire x1="0" y1="1.27" x2="1.27" y2="0" width="0.254" layer="94"/>
<text x="-1.905" y="1.905" size="1.778" layer="96">&gt;VALUE</text>
<pin name="+3V3" x="0" y="-2.54" visible="off" length="short" direction="sup" rot="R90"/>
</symbol>
</symbols>
<devicesets>
<deviceset name="FRAME-A4" prefix="FRAME">
<description>A4 landscape drawing frame</description>
<gates>
<gate name="G$1" symbol="FRAME-A4" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="CONN2" prefix="J">
<description>Two-way terminal</description>
<gates>
<gate name="G$1" symbol="CONN2" x="0" y="0"/>
</gates>
<devices>
<device name="" package="TERM2">
<connects>
<connect gate="G$1" pin="1" pad="1"/>
<connect gate="G$1" pin="2" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="D" prefix="D" uservalue="yes">
<description>Diode</description>
<gates>
<gate name="G$1" symbol="D" x="0" y="0"/>
</gates>
<devices>
<device name="" package="SOD123">
<connects>
<connect gate="G$1" pin="A" pad="1"/>
<connect gate="G$1" pin="C" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="REG" prefix="U" uservalue="yes">
<description>Fixed linear regulator</description>
<gates>
<gate name="G$1" symbol="REG" x="0" y="0"/>
</gates>
<devices>
<device name="" package="TO220">
<connects>
<connect gate="G$1" pin="GND" pad="2"/>
<connect gate="G$1" pin="IN" pad="1"/>
<connect gate="G$1" pin="OUT" pad="3"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="CPOL" prefix="C" uservalue="yes">
<description>Polarized capacitor</description>
<gates>
<gate name="G$1" symbol="CPOL" x="0" y="0"/>
</gates>
<devices>
<device name="" package="RADIAL2">
<connects>
<connect gate="G$1" pin="+" pad="1"/>
<connect gate="G$1" pin="-" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="C" prefix="C" uservalue="yes">
<description>Capacitor</description>
<gates>
<gate name="G$1" symbol="C" x="0" y="0"/>
</gates>
<devices>
<device name="-0603" package="C0603">
<connects>
<connect gate="G$1" pin="1" pad="1"/>
<connect gate="G$1" pin="2" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
<device name="-0805" package="C0805">
<connects>
<connect gate="G$1" pin="1" pad="1"/>
<connect gate="G$1" pin="2" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
<device name="-1206" package="C1206">
<connects>
<connect gate="G$1" pin="1" pad="1"/>
<connect gate="G$1" pin="2" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="L" prefix="L" uservalue="yes">
<description>Inductor</description>
<gates>
<gate name="G$1" symbol="L" x="0" y="0"/>
</gates>
<devices>
<device name="" package="C1206">
<connects>
<connect gate="G$1" pin="1" pad="1"/>
<connect gate="G$1" pin="2" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="CTRL16" prefix="U">
<description>Generic 16-pin controller</description>
<gates>
<gate name="G$1" symbol="CTRL16" x="0" y="0"/>
</gates>
<devices>
<device name="" package="SO16">
<connects>
<connect gate="G$1" pin="A0" pad="4"/>
<connect gate="G$1" pin="A1" pad="5"/>
<connect gate="G$1" pin="A2" pad="6"/>
<connect gate="G$1" pin="A3" pad="7"/>
<connect gate="G$1" pin="CLK" pad="3"/>
<connect gate="G$1" pin="P0" pad="16"/>
<connect gate="G$1" pin="P1" pad="15"/>
<connect gate="G$1" pin="P2" pad="14"/>
<connect gate="G$1" pin="P3" pad="13"/>
<connect gate="G$1" pin="P4" pad="12"/>
<connect gate="G$1" pin="P5" pad="11"/>
<connect gate="G$1" pin="P6" pad="10"/>
<connect gate="G$1" pin="P7" pad="9"/>
<connect gate="G$1" pin="RST" pad="2"/>
<connect gate="G$1" pin="VDD" pad="1"/>
<connect gate="G$1" pin="VSS" pad="8"/>
</connects>
<technologies>
<technology name="">
<attribute name="MPN" value="CTRL-16"/>
</technology>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="R" prefix="R" uservalue="yes">
<description>Resistor</description>
<gates>
<gate name="G$1" symbol="R" x="0" y="0"/>
</gates>
<devices>
<device name="-0603" package="R0603">
<connects>
<connect gate="G$1" pin="1" pad="1"/>
<connect gate="G$1" pin="2" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
<device name="-0402" package="R0402">
<connects>
<connect gate="G$1" pin="1" pad="1"/>
<connect gate="G$1" pin="2" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
<device name="-AX" package="AXIAL10">
<connects>
<connect gate="G$1" pin="1" pad="1"/>
<connect gate="G$1" pin="2" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="74*00" prefix="U">
<description>Quad two-input NAND</description>
<gates>
<gate name="A" symbol="NAND" x="0" y="30.48" swaplevel="1"/>
<gate name="B" symbol="NAND" x="0" y="10.16" swaplevel="1"/>
<gate name="C" symbol="NAND" x="0" y="-10.16" swaplevel="1"/>
<gate name="D" symbol="NAND" x="0" y="-30.48" swaplevel="1"/>
<gate name="P" symbol="PWR2" x="30.48" y="0" addlevel="request"/>
</gates>
<devices>
<device name="N" package="DIL14">
<connects>
<connect gate="A" pin="I0" pad="1"/>
<connect gate="A" pin="I1" pad="2"/>
<connect gate="A" pin="O" pad="3"/>
<connect gate="B" pin="I0" pad="4"/>
<connect gate="B" pin="I1" pad="5"/>
<connect gate="B" pin="O" pad="6"/>
<connect gate="C" pin="I0" pad="9"/>
<connect gate="C" pin="I1" pad="10"/>
<connect gate="C" pin="O" pad="8"/>
<connect gate="D" pin="I0" pad="12"/>
<connect gate="D" pin="I1" pad="13"/>
<connect gate="D" pin="O" pad="11"/>
<connect gate="P" pin="GND" pad="7"/>
<connect gate="P" pin="VCC" pad="14"/>
</connects>
<technologies>
<technology name="HC">
<attribute name="FAMILY" value="high-speed CMOS"/>
</technology>
<technology name="LV">
<attribute name="FAMILY" value="low-voltage CMOS"/>
</technology>
</technologies>
</device>
<device name="D" package="SO14">
<connects>
<connect gate="A" pin="I0" pad="1"/>
<connect gate="A" pin="I1" pad="2"/>
<connect gate="A" pin="O" pad="3"/>
<connect gate="B" pin="I0" pad="4"/>
<connect gate="B" pin="I1" pad="5"/>
<connect gate="B" pin="O" pad="6"/>
<connect gate="C" pin="I0" pad="9"/>
<connect gate="C" pin="I1" pad="10"/>
<connect gate="C" pin="O" pad="8"/>
<connect gate="D" pin="I0" pad="12"/>
<connect gate="D" pin="I1" pad="13"/>
<connect gate="D" pin="O" pad="11"/>
<connect gate="P" pin="GND" pad="7"/>
<connect gate="P" pin="VCC" pad="14"/>
</connects>
<technologies>
<technology name="HC">
<attribute name="FAMILY" value="high-speed CMOS"/>
</technology>
<technology name="LV">
<attribute name="FAMILY" value="low-voltage CMOS"/>
</technology>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="NPN" prefix="Q" uservalue="yes">
<description>NPN transistor</description>
<gates>
<gate name="G$1" symbol="NPN" x="0" y="0"/>
</gates>
<devices>
<device name="" package="SOT23">
<connects>
<connect gate="G$1" pin="B" pad="1"/>
<connect gate="G$1" pin="C" pad="3"/>
<connect gate="G$1" pin="E" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="LED" prefix="D" uservalue="yes">
<description>Light emitting diode</description>
<gates>
<gate name="G$1" symbol="LED" x="0" y="0"/>
</gates>
<devices>
<device name="" package="LED0603">
<connects>
<connect gate="G$1" pin="A" pad="1"/>
<connect gate="G$1" pin="C" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="NMOS" prefix="Q" uservalue="yes">
<description>N-channel MOSFET</description>
<gates>
<gate name="G$1" symbol="NMOS" x="0" y="0"/>
</gates>
<devices>
<device name="" package="SOT23">
<connects>
<connect gate="G$1" pin="D" pad="3"/>
<connect gate="G$1" pin="G" pad="1"/>
<connect gate="G$1" pin="S" pad="2"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="CONN20" prefix="J">
<description>Twenty-way header</description>
<gates>
<gate name="G$1" symbol="CONN20" x="0" y="0"/>
</gates>
<devices>
<device name="" package="HDR2X10">
<connects>
<connect gate="G$1" pin="1" pad="1"/>
<connect gate="G$1" pin="10" pad="10"/>
<connect gate="G$1" pin="11" pad="11"/>
<connect gate="G$1" pin="12" pad="12"/>
<connect gate="G$1" pin="13" pad="13"/>
<connect gate="G$1" pin="14" pad="14"/>
<connect gate="G$1" pin="15" pad="15"/>
<connect gate="G$1" pin="16" pad="16"/>
<connect gate="G$1" pin="17" pad="17"/>
<connect gate="G$1" pin="18" pad="18"/>
<connect gate="G$1" pin="19" pad="19"/>
<connect gate="G$1" pin="2" pad="2"/>
<connect gate="G$1" pin="20" pad="20"/>
<connect gate="G$1" pin="3" pad="3"/>
<connect gate="G$1" pin="4" pad="4"/>
<connect gate="G$1" pin="5" pad="5"/>
<connect gate="G$1" pin="6" pad="6"/>
<connect gate="G$1" pin="7" pad="7"/>
<connect gate="G$1" pin="8" pad="8"/>
<connect gate="G$1" pin="9" pad="9"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="CONN6" prefix="J">
<description>Six-way header</description>
<gates>
<gate name="G$1" symbol="CONN6" x="0" y="0"/>
</gates>
<devices>
<device name="" package="HDR1X6">
<connects>
<connect gate="G$1" pin="1" pad="1"/>
<connect gate="G$1" pin="2" pad="2"/>
<connect gate="G$1" pin="3" pad="3"/>
<connect gate="G$1" pin="4" pad="4"/>
<connect gate="G$1" pin="5" pad="5"/>
<connect gate="G$1" pin="6" pad="6"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="EXP6" prefix="J">
<description>Expansion header</description>
<gates>
<gate name="G$1" symbol="EXP6" x="0" y="0"/>
</gates>
<devices>
<device name="" package="HDR1X6">
<connects>
<connect gate="G$1" pin="+V" pad="1"/>
<connect gate="G$1" pin="GND" pad="6"/>
<connect gate="G$1" pin="IO1" pad="2"/>
<connect gate="G$1" pin="IO2" pad="3"/>
<connect gate="G$1" pin="IO3" pad="4"/>
<connect gate="G$1" pin="IO4" pad="5"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="OPAMP2" prefix="U" uservalue="yes">
<description>Dual operational amplifier</description>
<gates>
<gate name="A" symbol="OPAMP" x="0" y="10.16" swaplevel="1"/>
<gate name="B" symbol="OPAMP" x="0" y="-10.16" swaplevel="1"/>
<gate name="P" symbol="PWR2" x="20.32" y="0" addlevel="request"/>
</gates>
<devices>
<device name="" package="SO8">
<connects>
<connect gate="A" pin="+IN" pad="3"/>
<connect gate="A" pin="-IN" pad="2"/>
<connect gate="A" pin="OUT" pad="1"/>
<connect gate="B" pin="+IN" pad="5"/>
<connect gate="B" pin="-IN" pad="6"/>
<connect gate="B" pin="OUT" pad="7"/>
<connect gate="P" pin="GND" pad="4"/>
<connect gate="P" pin="VCC" pad="8"/>
</connects>
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="MH" prefix="H">
<description>Mounting hole</description>
<gates>
<gate name="G$1" symbol="MH" x="0" y="0"/>
</gates>
<devices>
<device name="" package="MH3">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="GND" prefix="SUPPLY">
<description>Supply symbol</description>
<gates>
<gate name="G$1" symbol="GND" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="VCC" prefix="SUPPLY">
<description>Supply symbol</description>
<gates>
<gate name="G$1" symbol="VCC" x="0" y="0"/>
</gates>
<devices>
<device name="">
<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
<deviceset name="+3V3" prefix="SUPPLY">
<description>Supply symbol</description>
<gates>
<gate name="G$1" symbol="+3V3" x="0" y="0"/>
</gates>
<devices>
<device name="">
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
<class number="0" name="default" width="0.254" drill="0">
<clearance class="0" value="0.254"/>
</class>
<class number="1" name="POWER" width="0.6" drill="0">
<clearance class="0" value="0.3"/>
<clearance class="1" value="0.3"/>
</class>
<class number="2" name="ground" width="0.8" drill="0.5">
<clearance class="2" value="0.35"/>
</class>
<class number="3" name="analog" width="0" drill="0">
<clearance class="0" value="0.5"/>
<clearance class="1" value="0.5"/>
<clearance class="2" value="0.5"/>
<clearance class="3" value="0.25"/>
</class>
</classes>
<parts>
<part name="FRAME1" library="synth-parts" deviceset="FRAME-A4" device=""/>
<part name="J1" library="synth-parts" deviceset="CONN2" device=""/>
<part name="D2" library="synth-parts" deviceset="D" device="" value="SD1"/>
<part name="U1" library="synth-parts" deviceset="REG" device="" value="LDO"/>
<part name="C1" library="synth-parts" deviceset="CPOL" device="" value="10u"/>
<part name="C2" library="synth-parts" deviceset="C" device="-0805" value="1u"/>
<part name="L1" library="synth-parts" deviceset="L" device="" value="10u"/>
<part name="C5" library="synth-parts" deviceset="C" device="-0603" value="1u"/>
<part name="U2" library="synth-parts" deviceset="CTRL16" device=""/>
<part name="R1" library="synth-parts" deviceset="R" device="-AX" value="10k"/>
<part name="C3" library="synth-parts" deviceset="C" device="-0603" value="100n"/>
<part name="U3" library="synth-parts" deviceset="74*00" device="N" technology="HC"/>
<part name="R6" library="synth-parts" deviceset="R" device="-0603" value="4k7"/>
<part name="Q1" library="synth-parts" deviceset="NPN" device="" value="NPN"/>
<part name="D1" library="synth-parts" deviceset="LED" device="" value="RED"/>
<part name="R8" library="synth-parts" deviceset="R" device="-0603" value="470"/>
<part name="R9" library="synth-parts" deviceset="R" device="-0603" value="100"/>
<part name="R10" library="synth-parts" deviceset="R" device="-0603" value="100k"/>
<part name="Q2" library="synth-parts" deviceset="NMOS" device="" value="NMOS"/>
<part name="J2" library="synth-parts" deviceset="CONN20" device=""/>
<part name="J3" library="synth-parts" deviceset="CONN6" device=""/>
<part name="J4" library="synth-parts" deviceset="EXP6" device=""/>
<part name="U4" library="synth-parts" deviceset="OPAMP2" device="" value="OPAMP2"/>
<part name="R2" library="synth-parts" deviceset="R" device="-0603" value="1k"/>
<part name="C4" library="synth-parts" deviceset="C" device="-0603" value="10n"/>
<part name="R3" library="synth-parts" deviceset="R" device="-0603" value="10k"/>
<part name="R7" library="synth-parts" deviceset="R" device="-0603" value="1k"/>
<part name="C6" library="synth-parts" deviceset="C" device="-0603" value="100n"/>
<part name="C7" library="synth-parts" deviceset="C" device="-0603" value="100n"/>
<part name="C8" library="synth-parts" deviceset="C" device="-0603" value="100n"/>
<part name="H1" library="synth-parts" deviceset="MH" device=""/>
<part name="H2" library="synth-parts" deviceset="MH" device=""/>
<part name="GND1" library="synth-parts" deviceset="GND" device=""/>
<part name="GND2" library="synth-parts" deviceset="GND" device=""/>
<part name="GND3" library="synth-parts" deviceset="GND" device=""/>
<part name="GND4" library="synth-parts" deviceset="GND" device=""/>
<part name="GND5" library="synth-parts" deviceset="GND" device=""/>
<part name="GND6" library="synth-parts" deviceset="GND" device=""/>
<part name="GND7" library="synth-parts" deviceset="GND" device=""/>
<part name="GND8" library="synth-parts" deviceset="GND" device=""/>
<part name="GND9" library="synth-parts" deviceset="GND" device=""/>
<part name="GND10" library="synth-parts" deviceset="GND" device=""/>
<part name="GND11" library="synth-parts" deviceset="GND" device=""/>
<part name="GND12" library="synth-parts" deviceset="GND" device=""/>
<part name="GND13" library="synth-parts" deviceset="GND" device=""/>
<part name="GND14" library="synth-parts" deviceset="GND" device=""/>
<part name="GND15" library="synth-parts" deviceset="GND" device=""/>
<part name="GND16" library="synth-parts" deviceset="GND" device=""/>
<part name="GND17" library="synth-parts" deviceset="GND" device=""/>
<part name="GND18" library="synth-parts" deviceset="GND" device=""/>
<part name="P1" library="synth-parts" deviceset="VCC" device=""/>
<part name="P2" library="synth-parts" deviceset="VCC" device=""/>
<part name="P3" library="synth-parts" deviceset="VCC" device=""/>
<part name="P4" library="synth-parts" deviceset="VCC" device=""/>
<part name="P5" library="synth-parts" deviceset="VCC" device=""/>
<part name="P6" library="synth-parts" deviceset="VCC" device=""/>
<part name="P31" library="synth-parts" deviceset="+3V3" device=""/>
<part name="P32" library="synth-parts" deviceset="+3V3" device=""/>
<part name="FRAME101" library="synth-parts" deviceset="FRAME-A4" device=""/>
<part name="J101" library="synth-parts" deviceset="CONN2" device=""/>
<part name="D102" library="synth-parts" deviceset="D" device="" value="SD1"/>
<part name="U101" library="synth-parts" deviceset="REG" device="" value="LDO"/>
<part name="C101" library="synth-parts" deviceset="CPOL" device="" value="10u"/>
<part name="C102" library="synth-parts" deviceset="C" device="-0805" value="1u"/>
<part name="L101" library="synth-parts" deviceset="L" device="" value="10u"/>
<part name="C105" library="synth-parts" deviceset="C" device="-0603" value="1u"/>
<part name="U102" library="synth-parts" deviceset="CTRL16" device=""/>
<part name="R101" library="synth-parts" deviceset="R" device="-AX" value="10k"/>
<part name="C103" library="synth-parts" deviceset="C" device="-0603" value="100n"/>
<part name="U103" library="synth-parts" deviceset="74*00" device="N" technology="HC"/>
<part name="R106" library="synth-parts" deviceset="R" device="-0603" value="4k7"/>
<part name="Q101" library="synth-parts" deviceset="NPN" device="" value="NPN"/>
<part name="D101" library="synth-parts" deviceset="LED" device="" value="RED"/>
<part name="R108" library="synth-parts" deviceset="R" device="-0603" value="470"/>
<part name="R109" library="synth-parts" deviceset="R" device="-0603" value="100"/>
<part name="R110" library="synth-parts" deviceset="R" device="-0603" value="100k"/>
<part name="Q102" library="synth-parts" deviceset="NMOS" device="" value="NMOS"/>
<part name="J102" library="synth-parts" deviceset="CONN20" device=""/>
<part name="J103" library="synth-parts" deviceset="CONN6" device=""/>
<part name="J104" library="synth-parts" deviceset="EXP6" device=""/>
<part name="U104" library="synth-parts" deviceset="OPAMP2" device="" value="OPAMP2"/>
<part name="R102" library="synth-parts" deviceset="R" device="-0603" value="1k"/>
<part name="C104" library="synth-parts" deviceset="C" device="-0603" value="10n"/>
<part name="R103" library="synth-parts" deviceset="R" device="-0603" value="10k"/>
<part name="R107" library="synth-parts" deviceset="R" device="-0603" value="1k"/>
<part name="C106" library="synth-parts" deviceset="C" device="-0603" value="100n"/>
<part name="C107" library="synth-parts" deviceset="C" device="-0603" value="100n"/>
<part name="C108" library="synth-parts" deviceset="C" device="-0603" value="100n"/>
<part name="H101" library="synth-parts" deviceset="MH" device=""/>
<part name="H102" library="synth-parts" deviceset="MH" device=""/>
<part name="GND101" library="synth-parts" deviceset="GND" device=""/>
<part name="GND102" library="synth-parts" deviceset="GND" device=""/>
<part name="GND103" library="synth-parts" deviceset="GND" device=""/>
<part name="GND104" library="synth-parts" deviceset="GND" device=""/>
<part name="GND105" library="synth-parts" deviceset="GND" device=""/>
<part name="GND106" library="synth-parts" deviceset="GND" device=""/>
<part name="GND107" library="synth-parts" deviceset="GND" device=""/>
<part name="GND108" library="synth-parts" deviceset="GND" device=""/>
<part name="GND109" library="synth-parts" deviceset="GND" device=""/>
<part name="GND110" library="synth-parts" deviceset="GND" device=""/>
<part name="GND111" library="synth-parts" deviceset="GND" device=""/>
<part name="GND112" library="synth-parts" deviceset="GND" device=""/>
<part name="GND113" library="synth-parts" deviceset="GND" device=""/>
<part name="GND114" library="synth-parts" deviceset="GND" device=""/>
<part name="GND115" library="synth-parts" deviceset="GND" device=""/>
<part name="GND116" library="synth-parts" deviceset="GND" device=""/>
<part name="GND117" library="synth-parts" deviceset="GND" device=""/>
<part name="GND118" library="synth-parts" deviceset="GND" device=""/>
<part name="P101" library="synth-parts" deviceset="VCC" device=""/>
<part name="P102" library="synth-parts" deviceset="VCC" device=""/>
<part name="P103" library="synth-parts" deviceset="VCC" device=""/>
<part name="P104" library="synth-parts" deviceset="VCC" device=""/>
<part name="P105" library="synth-parts" deviceset="VCC" device=""/>
<part name="P106" library="synth-parts" deviceset="VCC" device=""/>
<part name="P131" library="synth-parts" deviceset="+3V3" device=""/>
<part name="P132" library="synth-parts" deviceset="+3V3" device=""/>
</parts>
<sheets>
<sheet>
<plain>
<text x="50.8" y="180.34" size="2.54" layer="97">Synthetic test circuit</text>
</plain>
<instances>
<instance part="FRAME1" gate="G$1" x="0" y="0" smashed="yes">
<attribute name="DRAWING_NAME" x="180.34" y="12.7" size="2.54" layer="94"/>
<attribute name="SHEET" x="180.34" y="2.54" size="2.54" layer="94"/>
<attribute name="LAST_DATE_TIME" x="228.6" y="2.54" size="2.54" layer="94"/>
</instance>
<instance part="J1" gate="G$1" x="20.32" y="157.48" smashed="yes" rot="MR0">
<attribute name="NAME" x="22.86" y="163.195" size="1.778" layer="95" rot="MR0"/>
<attribute name="VALUE" x="22.86" y="152.4" size="1.778" layer="96" rot="MR0"/>
</instance>
<instance part="D2" gate="G$1" x="40.64" y="160.02" smashed="yes">
<attribute name="NAME" x="38.1" y="161.925" size="1.778" layer="95"/>
<attribute name="VALUE" x="38.1" y="156.21" size="1.778" layer="96"/>
</instance>
<instance part="U1" gate="G$1" x="66.04" y="160.02" smashed="yes">
<attribute name="NAME" x="60.96" y="163.195" size="1.778" layer="95"/>
<attribute name="VALUE" x="60.96" y="154.305" size="1.778" layer="96"/>
</instance>
<instance part="C1" gate="G$1" x="50.8" y="152.4" smashed="yes" rot="R270">
<attribute name="NAME" x="52.959" y="154.94" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="46.99" y="154.94" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="C2" gate="G$1" x="81.28" y="152.4" smashed="yes" rot="R270">
<attribute name="NAME" x="83.439" y="154.94" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="77.47" y="154.94" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="L1" gate="G$1" x="106.68" y="160.02" smashed="yes">
<attribute name="NAME" x="102.87" y="161.5186" size="1.778" layer="95"/>
<attribute name="VALUE" x="102.87" y="156.718" size="1.778" layer="96"/>
</instance>
<instance part="C5" gate="G$1" x="121.92" y="152.4" smashed="yes" rot="R270">
<attribute name="NAME" x="124.079" y="154.94" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="118.11" y="154.94" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="U2" gate="G$1" x="152.4" y="88.9" smashed="yes">
<attribute name="NAME" x="144.78" y="102.235" size="1.778" layer="95"/>
<attribute name="VALUE" x="144.78" y="76.2" size="1.778" layer="96"/>
</instance>
<instance part="R1" gate="G$1" x="114.3" y="101.6" smashed="yes" rot="R90">
<attribute name="NAME" x="112.8014" y="97.79" size="1.778" layer="95" rot="R90"/>
<attribute name="VALUE" x="117.602" y="97.79" size="1.778" layer="96" rot="R90"/>
</instance>
<instance part="C3" gate="G$1" x="121.92" y="91.44" smashed="yes" rot="R270">
<attribute name="NAME" x="124.079" y="93.98" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="118.11" y="93.98" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="U3" gate="A" x="172.72" y="157.48" smashed="yes">
<attribute name="NAME" x="167.64" y="163.195" size="1.778" layer="95"/>
<attribute name="VALUE" x="167.64" y="149.86" size="1.778" layer="96"/>
</instance>
<instance part="U3" gate="B" x="208.28" y="157.48" smashed="yes">
<attribute name="NAME" x="203.2" y="163.195" size="1.778" layer="95"/>
<attribute name="VALUE" x="203.2" y="149.86" size="1.778" layer="96"/>
</instance>
<instance part="U3" gate="C" x="172.72" y="132.08" smashed="yes">
<attribute name="NAME" x="167.64" y="137.795" size="1.778" layer="95"/>
<attribute name="VALUE" x="167.64" y="124.46" size="1.778" layer="96"/>
</instance>
<instance part="U3" gate="D" x="203.2" y="116.84" smashed="yes" rot="MR0">
<attribute name="NAME" x="208.28" y="122.555" size="1.778" layer="95" rot="MR0"/>
<attribute name="VALUE" x="208.28" y="109.22" size="1.778" layer="96" rot="MR0"/>
</instance>
<instance part="U3" gate="P" x="101.6" y="132.08" smashed="yes">
<attribute name="NAME" x="100.33" y="130.81" size="1.778" layer="95"/>
</instance>
<instance part="R6" gate="G$1" x="236.22" y="132.08" smashed="yes">
<attribute name="NAME" x="232.41" y="133.5786" size="1.778" layer="95"/>
<attribute name="VALUE" x="232.41" y="128.778" size="1.778" layer="96"/>
</instance>
<instance part="Q1" gate="G$1" x="248.92" y="132.08" smashed="yes">
<attribute name="NAME" x="252.73" y="132.715" size="1.778" layer="95"/>
<attribute name="VALUE" x="252.73" y="130.175" size="1.778" layer="96"/>
</instance>
<instance part="D1" gate="G$1" x="251.46" y="144.78" smashed="yes" rot="R270">
<attribute name="NAME" x="254.635" y="147.32" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="247.65" y="147.32" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="R8" gate="G$1" x="251.46" y="154.94" smashed="yes" rot="R90">
<attribute name="NAME" x="249.9614" y="151.13" size="1.778" layer="95" rot="R90"/>
<attribute name="VALUE" x="254.762" y="151.13" size="1.778" layer="96" rot="R90"/>
</instance>
<instance part="R9" gate="G$1" x="236.22" y="76.2" smashed="yes">
<attribute name="NAME" x="232.41" y="77.6986" size="1.778" layer="95"/>
<attribute name="VALUE" x="232.41" y="72.898" size="1.778" layer="96"/>
</instance>
<instance part="R10" gate="G$1" x="243.84" y="68.58" smashed="yes" rot="R90">
<attribute name="NAME" x="242.3414" y="64.77" size="1.778" layer="95" rot="R90"/>
<attribute name="VALUE" x="247.142" y="64.77" size="1.778" layer="96" rot="R90"/>
</instance>
<instance part="Q2" gate="G$1" x="248.92" y="76.2" smashed="yes">
<attribute name="NAME" x="252.73" y="76.835" size="1.778" layer="95"/>
<attribute name="VALUE" x="252.73" y="74.295" size="1.778" layer="96"/>
</instance>
<instance part="J2" gate="G$1" x="215.9" y="50.8" smashed="yes">
<attribute name="NAME" x="210.82" y="64.135" size="1.778" layer="95"/>
<attribute name="VALUE" x="210.82" y="33.02" size="1.778" layer="96"/>
</instance>
<instance part="J3" gate="G$1" x="20.32" y="96.52" smashed="yes" rot="MR0">
<attribute name="NAME" x="22.86" y="107.315" size="1.778" layer="95" rot="MR0"/>
<attribute name="VALUE" x="22.86" y="86.36" size="1.778" layer="96" rot="MR0"/>
</instance>
<instance part="J4" gate="G$1" x="20.32" y="121.92" smashed="yes" rot="MR0">
<attribute name="NAME" x="22.86" y="132.715" size="1.778" layer="95" rot="MR0"/>
<attribute name="VALUE" x="22.86" y="111.76" size="1.778" layer="96" rot="MR0"/>
</instance>
<instance part="U4" gate="A" x="86.36" y="50.8" smashed="yes">
<attribute name="NAME" x="88.9" y="54.61" size="1.778" layer="95"/>
<attribute name="VALUE" x="88.9" y="45.72" size="1.778" layer="96"/>
</instance>
<instance part="U4" gate="B" x="127" y="25.4" smashed="yes">
<attribute name="NAME" x="129.54" y="29.21" size="1.778" layer="95"/>
<attribute name="VALUE" x="129.54" y="20.32" size="1.778" layer="96"/>
</instance>
<instance part="U4" gate="P" x="55.88" y="20.32" smashed="yes">
<attribute name="NAME" x="54.61" y="19.05" size="1.778" layer="95"/>
</instance>
<instance part="R2" gate="G$1" x="63.5" y="53.34" smashed="yes">
<attribute name="NAME" x="59.69" y="54.8386" size="1.778" layer="95"/>
<attribute name="VALUE" x="59.69" y="50.038" size="1.778" layer="96"/>
</instance>
<instance part="C4" gate="G$1" x="73.66" y="45.72" smashed="yes" rot="R270">
<attribute name="NAME" x="75.819" y="48.26" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="69.85" y="48.26" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="R3" gate="G$1" x="86.36" y="38.1" smashed="yes">
<attribute name="NAME" x="82.55" y="39.5986" size="1.778" layer="95"/>
<attribute name="VALUE" x="82.55" y="34.798" size="1.778" layer="96"/>
</instance>
<instance part="R7" gate="G$1" x="109.22" y="27.94" smashed="yes">
<attribute name="NAME" x="105.41" y="29.4386" size="1.778" layer="95"/>
<attribute name="VALUE" x="105.41" y="24.638" size="1.778" layer="96"/>
</instance>
<instance part="C6" gate="G$1" x="25.4" y="50.8" smashed="yes" rot="R270">
<attribute name="NAME" x="27.559" y="53.34" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="21.59" y="53.34" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="C7" gate="G$1" x="35.56" y="50.8" smashed="yes" rot="R270">
<attribute name="NAME" x="37.719" y="53.34" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="31.75" y="53.34" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="C8" gate="G$1" x="45.72" y="50.8" smashed="yes" rot="R270">
<attribute name="NAME" x="47.879" y="53.34" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="41.91" y="53.34" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="H1" gate="G$1" x="12.7" y="177.8" smashed="yes">
<attribute name="NAME" x="10.16" y="180.34" size="1.778" layer="95"/>
</instance>
<instance part="H2" gate="G$1" x="30.48" y="177.8" smashed="yes">
<attribute name="NAME" x="27.94" y="180.34" size="1.778" layer="95"/>
</instance>
<instance part="GND1" gate="G$1" x="50.8" y="142.24" smashed="yes">
<attribute name="VALUE" x="48.26" y="139.7" size="1.778" layer="96"/>
</instance>
<instance part="GND2" gate="G$1" x="30.48" y="142.24" smashed="yes">
<attribute name="VALUE" x="27.94" y="139.7" size="1.778" layer="96"/>
</instance>
<instance part="GND3" gate="G$1" x="66.04" y="142.24" smashed="yes">
<attribute name="VALUE" x="63.5" y="139.7" size="1.778" layer="96"/>
</instance>
<instance part="GND4" gate="G$1" x="81.28" y="142.24" smashed="yes">
<attribute name="VALUE" x="78.74" y="139.7" size="1.778" layer="96"/>
</instance>
<instance part="GND5" gate="G$1" x="121.92" y="142.24" smashed="yes">
<attribute name="VALUE" x="119.38" y="139.7" size="1.778" layer="96"/>
</instance>
<instance part="GND6" gate="G$1" x="134.62" y="71.12" smashed="yes">
<attribute name="VALUE" x="132.08" y="68.58" size="1.778" layer="96"/>
</instance>
<instance part="GND7" gate="G$1" x="121.92" y="73.66" smashed="yes">
<attribute name="VALUE" x="119.38" y="71.12" size="1.778" layer="96"/>
</instance>
<instance part="GND8" gate="G$1" x="251.46" y="119.38" smashed="yes">
<attribute name="VALUE" x="248.92" y="116.84" size="1.778" layer="96"/>
</instance>
<instance part="GND9" gate="G$1" x="251.46" y="55.88" smashed="yes">
<attribute name="VALUE" x="248.92" y="53.34" size="1.778" layer="96"/>
</instance>
<instance part="GND10" gate="G$1" x="243.84" y="55.88" smashed="yes">
<attribute name="VALUE" x="241.3" y="53.34" size="1.778" layer="96"/>
</instance>
<instance part="GND11" gate="G$1" x="203.2" y="30.48" smashed="yes">
<attribute name="VALUE" x="200.66" y="27.94" size="1.778" layer="96"/>
</instance>
<instance part="GND12" gate="G$1" x="231.14" y="30.48" smashed="yes">
<attribute name="VALUE" x="228.6" y="27.94" size="1.778" layer="96"/>
</instance>
<instance part="GND13" gate="G$1" x="101.6" y="119.38" smashed="yes">
<attribute name="VALUE" x="99.06" y="116.84" size="1.778" layer="96"/>
</instance>
<instance part="GND14" gate="G$1" x="30.48" y="83.82" smashed="yes">
<attribute name="VALUE" x="27.94" y="81.28" size="1.778" layer="96"/>
</instance>
<instance part="GND15" gate="G$1" x="73.66" y="35.56" smashed="yes">
<attribute name="VALUE" x="71.12" y="33.02" size="1.778" layer="96"/>
</instance>
<instance part="GND16" gate="G$1" x="55.88" y="7.62" smashed="yes">
<attribute name="VALUE" x="53.34" y="5.08" size="1.778" layer="96"/>
</instance>
<instance part="GND17" gate="G$1" x="17.78" y="40.64" smashed="yes">
<attribute name="VALUE" x="15.24" y="38.1" size="1.778" layer="96"/>
</instance>
<instance part="GND18" gate="G$1" x="33.02" y="109.22" smashed="yes">
<attribute name="VALUE" x="30.48" y="106.68" size="1.778" layer="96"/>
</instance>
<instance part="P1" gate="G$1" x="88.9" y="162.56" smashed="yes">
<attribute name="VALUE" x="86.995" y="164.465" size="1.778" layer="96"/>
</instance>
<instance part="P2" gate="G$1" x="134.62" y="104.14" smashed="yes">
<attribute name="VALUE" x="132.715" y="106.045" size="1.778" layer="96"/>
</instance>
<instance part="P3" gate="G$1" x="114.3" y="111.76" smashed="yes">
<attribute name="VALUE" x="112.395" y="113.665" size="1.778" layer="96"/>
</instance>
<instance part="P4" gate="G$1" x="251.46" y="167.64" smashed="yes">
<attribute name="VALUE" x="249.555" y="169.545" size="1.778" layer="96"/>
</instance>
<instance part="P5" gate="G$1" x="101.6" y="144.78" smashed="yes">
<attribute name="VALUE" x="99.695" y="146.685" size="1.778" layer="96"/>
</instance>
<instance part="P6" gate="G$1" x="17.78" y="60.96" smashed="yes">
<attribute name="VALUE" x="15.875" y="62.865" size="1.778" layer="96"/>
</instance>
<instance part="P31" gate="G$1" x="116.84" y="162.56" smashed="yes">
<attribute name="VALUE" x="114.935" y="164.465" size="1.778" layer="96"/>
</instance>
<instance part="P32" gate="G$1" x="55.88" y="33.02" smashed="yes">
<attribute name="VALUE" x="53.975" y="34.925" size="1.778" layer="96"/>
</instance>
</instances>
<busses>
<bus name="D[0..7]">
<segment>
<wire x1="177.8" y1="104.14" x2="177.8" y2="43.18" width="0.762" layer="92"/>
<label x="177.8" y="106.68" size="1.778" layer="95"/>
</segment>
</bus>
</busses>
<nets>
<net name="VRAW" class="1">
<segment>
<pinref part="J1" gate="G$1" pin="1"/>
<pinref part="D2" gate="G$1" pin="A"/>
<wire x1="27.94" y1="160.02" x2="38.1" y2="160.02" width="0.1524" layer="91"/>
</segment>
</net>
<net name="VIN" class="1">
<segment>
<pinref part="D2" gate="G$1" pin="C"/>
<pinref part="U1" gate="G$1" pin="IN"/>
<wire x1="43.18" y1="160.02" x2="50.8" y2="160.02" width="0.1524" layer="91"/>
<pinref part="C1" gate="G$1" pin="+"/>
<wire x1="50.8" y1="160.02" x2="58.42" y2="160.02" width="0.1524" layer="91"/>
<wire x1="50.8" y1="160.02" x2="50.8" y2="154.94" width="0.1524" layer="91"/>
<junction x="50.8" y="160.02"/>
</segment>
</net>
<net name="GND" class="2">
<segment>
<pinref part="C1" gate="G$1" pin="-"/>
<pinref part="GND1" gate="G$1" pin="GND"/>
<wire x1="50.8" y1="149.86" x2="50.8" y2="144.78" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J1" gate="G$1" pin="2"/>
<wire x1="27.94" y1="157.48" x2="30.48" y2="157.48" width="0.1524" layer="91"/>
<pinref part="GND2" gate="G$1" pin="GND"/>
<wire x1="30.48" y1="157.48" x2="30.48" y2="144.78" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U1" gate="G$1" pin="GND"/>
<pinref part="GND3" gate="G$1" pin="GND"/>
<wire x1="66.04" y1="154.94" x2="66.04" y2="144.78" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="C2" gate="G$1" pin="2"/>
<pinref part="GND4" gate="G$1" pin="GND"/>
<wire x1="81.28" y1="149.86" x2="81.28" y2="144.78" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="C5" gate="G$1" pin="2"/>
<pinref part="GND5" gate="G$1" pin="GND"/>
<wire x1="121.92" y1="149.86" x2="121.92" y2="144.78" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U2" gate="G$1" pin="VSS"/>
<wire x1="139.7" y1="81.28" x2="134.62" y2="81.28" width="0.1524" layer="91"/>
<pinref part="GND6" gate="G$1" pin="GND"/>
<wire x1="134.62" y1="81.28" x2="134.62" y2="73.66" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="C3" gate="G$1" pin="2"/>
<pinref part="GND7" gate="G$1" pin="GND"/>
<wire x1="121.92" y1="88.9" x2="121.92" y2="76.2" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="19"/>
<wire x1="205.74" y1="38.1" x2="203.2" y2="38.1" width="0.1524" layer="91"/>
<pinref part="GND11" gate="G$1" pin="GND"/>
<wire x1="203.2" y1="38.1" x2="203.2" y2="33.02" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="8"/>
<wire x1="226.06" y1="53.34" x2="231.14" y2="53.34" width="0.1524" layer="91"/>
<pinref part="GND12" gate="G$1" pin="GND"/>
<wire x1="231.14" y1="53.34" x2="231.14" y2="50.8" width="0.1524" layer="91"/>
<pinref part="J2" gate="G$1" pin="10"/>
<wire x1="231.14" y1="50.8" x2="231.14" y2="48.26" width="0.1524" layer="91"/>
<wire x1="231.14" y1="48.26" x2="231.14" y2="45.72" width="0.1524" layer="91"/>
<wire x1="231.14" y1="45.72" x2="231.14" y2="43.18" width="0.1524" layer="91"/>
<wire x1="231.14" y1="43.18" x2="231.14" y2="40.64" width="0.1524" layer="91"/>
<wire x1="231.14" y1="40.64" x2="231.14" y2="38.1" width="0.1524" layer="91"/>
<wire x1="231.14" y1="38.1" x2="231.14" y2="33.02" width="0.1524" layer="91"/>
<wire x1="226.06" y1="50.8" x2="231.14" y2="50.8" width="0.1524" layer="91"/>
<junction x="231.14" y="50.8"/>
<pinref part="J2" gate="G$1" pin="12"/>
<wire x1="226.06" y1="48.26" x2="231.14" y2="48.26" width="0.1524" layer="91"/>
<junction x="231.14" y="48.26"/>
<pinref part="J2" gate="G$1" pin="14"/>
<wire x1="226.06" y1="45.72" x2="231.14" y2="45.72" width="0.1524" layer="91"/>
<junction x="231.14" y="45.72"/>
<pinref part="J2" gate="G$1" pin="16"/>
<wire x1="226.06" y1="43.18" x2="231.14" y2="43.18" width="0.1524" layer="91"/>
<junction x="231.14" y="43.18"/>
<pinref part="J2" gate="G$1" pin="18"/>
<wire x1="226.06" y1="40.64" x2="231.14" y2="40.64" width="0.1524" layer="91"/>
<junction x="231.14" y="40.64"/>
<pinref part="J2" gate="G$1" pin="20"/>
<wire x1="226.06" y1="38.1" x2="231.14" y2="38.1" width="0.1524" layer="91"/>
<junction x="231.14" y="38.1"/>
</segment>
<segment>
<pinref part="Q1" gate="G$1" pin="E"/>
<pinref part="GND8" gate="G$1" pin="GND"/>
<wire x1="251.46" y1="127" x2="251.46" y2="121.92" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U3" gate="P" pin="GND"/>
<pinref part="GND13" gate="G$1" pin="GND"/>
<wire x1="101.6" y1="124.46" x2="101.6" y2="121.92" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="R10" gate="G$1" pin="1"/>
<pinref part="GND10" gate="G$1" pin="GND"/>
<wire x1="243.84" y1="63.5" x2="243.84" y2="58.42" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="Q2" gate="G$1" pin="S"/>
<pinref part="GND9" gate="G$1" pin="GND"/>
<wire x1="251.46" y1="71.12" x2="251.46" y2="58.42" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J3" gate="G$1" pin="6"/>
<wire x1="27.94" y1="91.44" x2="30.48" y2="91.44" width="0.1524" layer="91"/>
<pinref part="GND14" gate="G$1" pin="GND"/>
<wire x1="30.48" y1="91.44" x2="30.48" y2="86.36" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J4" gate="G$1" pin="GND"/>
<wire x1="27.94" y1="116.84" x2="33.02" y2="116.84" width="0.1524" layer="91"/>
<pinref part="GND18" gate="G$1" pin="GND"/>
<wire x1="33.02" y1="116.84" x2="33.02" y2="111.76" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="C4" gate="G$1" pin="2"/>
<pinref part="GND15" gate="G$1" pin="GND"/>
<wire x1="73.66" y1="43.18" x2="73.66" y2="38.1" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U4" gate="P" pin="GND"/>
<pinref part="GND16" gate="G$1" pin="GND"/>
<wire x1="55.88" y1="12.7" x2="55.88" y2="10.16" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="C6" gate="G$1" pin="2"/>
<wire x1="25.4" y1="48.26" x2="25.4" y2="43.18" width="0.1524" layer="91"/>
<wire x1="25.4" y1="43.18" x2="35.56" y2="43.18" width="0.1524" layer="91"/>
<pinref part="C8" gate="G$1" pin="2"/>
<wire x1="35.56" y1="43.18" x2="45.72" y2="43.18" width="0.1524" layer="91"/>
<wire x1="45.72" y1="43.18" x2="45.72" y2="48.26" width="0.1524" layer="91"/>
<pinref part="C7" gate="G$1" pin="2"/>
<wire x1="35.56" y1="48.26" x2="35.56" y2="43.18" width="0.1524" layer="91"/>
<junction x="35.56" y="43.18"/>
<pinref part="GND17" gate="G$1" pin="GND"/>
<wire x1="25.4" y1="43.18" x2="17.78" y2="43.18" width="0.1524" layer="91"/>
<junction x="25.4" y="43.18"/>
</segment>
</net>
<net name="VCC" class="1">
<segment>
<pinref part="U1" gate="G$1" pin="OUT"/>
<pinref part="P1" gate="G$1" pin="VCC"/>
<wire x1="73.66" y1="160.02" x2="81.28" y2="160.02" width="0.1524" layer="91"/>
<pinref part="C2" gate="G$1" pin="1"/>
<wire x1="81.28" y1="160.02" x2="88.9" y2="160.02" width="0.1524" layer="91"/>
<wire x1="81.28" y1="160.02" x2="81.28" y2="154.94" width="0.1524" layer="91"/>
<junction x="81.28" y="160.02"/>
<pinref part="L1" gate="G$1" pin="1"/>
<wire x1="88.9" y1="160.02" x2="101.6" y2="160.02" width="0.1524" layer="91"/>
<junction x="88.9" y="160.02"/>
</segment>
<segment>
<pinref part="U2" gate="G$1" pin="VDD"/>
<wire x1="139.7" y1="99.06" x2="134.62" y2="99.06" width="0.1524" layer="91"/>
<pinref part="P2" gate="G$1" pin="VCC"/>
<wire x1="134.62" y1="99.06" x2="134.62" y2="101.6" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="R1" gate="G$1" pin="2"/>
<pinref part="P3" gate="G$1" pin="VCC"/>
<wire x1="114.3" y1="106.68" x2="114.3" y2="109.22" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="17"/>
<wire x1="205.74" y1="40.64" x2="195.58" y2="40.64" width="0.1524" layer="91"/>
<label x="195.58" y="40.64" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="R8" gate="G$1" pin="2"/>
<pinref part="P4" gate="G$1" pin="VCC"/>
<wire x1="251.46" y1="160.02" x2="251.46" y2="165.1" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U3" gate="P" pin="VCC"/>
<pinref part="P5" gate="G$1" pin="VCC"/>
<wire x1="101.6" y1="139.7" x2="101.6" y2="142.24" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J4" gate="G$1" pin="+V"/>
<wire x1="27.94" y1="129.54" x2="38.1" y2="129.54" width="0.1524" layer="91"/>
<label x="38.1" y="129.54" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="C6" gate="G$1" pin="1"/>
<wire x1="25.4" y1="53.34" x2="25.4" y2="58.42" width="0.1524" layer="91"/>
<wire x1="25.4" y1="58.42" x2="35.56" y2="58.42" width="0.1524" layer="91"/>
<pinref part="C8" gate="G$1" pin="1"/>
<wire x1="35.56" y1="58.42" x2="45.72" y2="58.42" width="0.1524" layer="91"/>
<wire x1="45.72" y1="58.42" x2="45.72" y2="53.34" width="0.1524" layer="91"/>
<pinref part="C7" gate="G$1" pin="1"/>
<wire x1="35.56" y1="53.34" x2="35.56" y2="58.42" width="0.1524" layer="91"/>
<junction x="35.56" y="58.42"/>
<pinref part="P6" gate="G$1" pin="VCC"/>
<wire x1="25.4" y1="58.42" x2="17.78" y2="58.42" width="0.1524" layer="91"/>
<junction x="25.4" y="58.42"/>
</segment>
</net>
<net name="+3V3" class="1">
<segment>
<pinref part="L1" gate="G$1" pin="2"/>
<pinref part="P31" gate="G$1" pin="+3V3"/>
<wire x1="111.76" y1="160.02" x2="116.84" y2="160.02" width="0.1524" layer="91"/>
<wire x1="116.84" y1="160.02" x2="121.92" y2="160.02" width="0.1524" layer="91"/>
<junction x="116.84" y="160.02"/>
<pinref part="C5" gate="G$1" pin="1"/>
<wire x1="121.92" y1="160.02" x2="121.92" y2="154.94" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U4" gate="P" pin="VCC"/>
<pinref part="P32" gate="G$1" pin="+3V3"/>
<wire x1="55.88" y1="27.94" x2="55.88" y2="30.48" width="0.1524" layer="91"/>
</segment>
</net>
<net name="RST" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="RST"/>
<pinref part="R1" gate="G$1" pin="1"/>
<wire x1="139.7" y1="96.52" x2="121.92" y2="96.52" width="0.1524" layer="91"/>
<pinref part="C3" gate="G$1" pin="1"/>
<wire x1="121.92" y1="96.52" x2="114.3" y2="96.52" width="0.1524" layer="91"/>
<wire x1="121.92" y1="96.52" x2="121.92" y2="93.98" width="0.1524" layer="91"/>
<junction x="121.92" y="96.52"/>
<label x="129.54" y="96.52" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U3" gate="D" pin="I1"/>
<wire x1="213.36" y1="114.3" x2="220.98" y2="114.3" width="0.1524" layer="91"/>
<label x="220.98" y="114.3" size="1.778" layer="95"/>
</segment>
</net>
<net name="CLK" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="CLK"/>
<wire x1="139.7" y1="93.98" x2="129.54" y2="93.98" width="0.1524" layer="91"/>
<label x="129.54" y="93.98" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="2"/>
<wire x1="226.06" y1="60.96" x2="236.22" y2="60.96" width="0.1524" layer="91"/>
<label x="236.22" y="60.96" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U3" gate="A" pin="I0"/>
<wire x1="162.56" y1="160.02" x2="152.4" y2="160.02" width="0.1524" layer="91"/>
<label x="152.4" y="160.02" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="J3" gate="G$1" pin="3"/>
<wire x1="27.94" y1="99.06" x2="35.56" y2="99.06" width="0.1524" layer="91"/>
<label x="35.56" y="99.06" size="1.778" layer="95"/>
</segment>
</net>
<net name="SENSE0" class="3">
<segment>
<pinref part="U2" gate="G$1" pin="A0"/>
<wire x1="139.7" y1="91.44" x2="129.54" y2="91.44" width="0.1524" layer="91"/>
<label x="129.54" y="91.44" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U4" gate="A" pin="OUT"/>
<wire x1="93.98" y1="50.8" x2="96.52" y2="50.8" width="0.1524" layer="91"/>
<label x="101.6" y="50.8" size="1.778" layer="95"/>
<pinref part="R3" gate="G$1" pin="2"/>
<wire x1="96.52" y1="50.8" x2="101.6" y2="50.8" width="0.1524" layer="91"/>
<wire x1="91.44" y1="38.1" x2="96.52" y2="38.1" width="0.1524" layer="91"/>
<wire x1="96.52" y1="38.1" x2="96.52" y2="50.8" width="0.1524" layer="91"/>
<junction x="96.52" y="50.8"/>
</segment>
</net>
<net name="SENSE1" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="A1"/>
<wire x1="139.7" y1="88.9" x2="129.54" y2="88.9" width="0.1524" layer="91"/>
<label x="129.54" y="88.9" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U4" gate="B" pin="OUT"/>
<wire x1="134.62" y1="25.4" x2="139.7" y2="25.4" width="0.1524" layer="91"/>
<label x="144.78" y="25.4" size="1.778" layer="95"/>
<pinref part="U4" gate="B" pin="-IN"/>
<wire x1="139.7" y1="25.4" x2="144.78" y2="25.4" width="0.1524" layer="91"/>
<wire x1="119.38" y1="22.86" x2="116.84" y2="22.86" width="0.1524" layer="91"/>
<wire x1="116.84" y1="22.86" x2="116.84" y2="15.24" width="0.1524" layer="91"/>
<wire x1="116.84" y1="15.24" x2="139.7" y2="15.24" width="0.1524" layer="91"/>
<wire x1="139.7" y1="15.24" x2="139.7" y2="25.4" width="0.1524" layer="91"/>
<junction x="139.7" y="25.4"/>
</segment>
</net>
<net name="IN2" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="A2"/>
<wire x1="139.7" y1="86.36" x2="129.54" y2="86.36" width="0.1524" layer="91"/>
<label x="129.54" y="86.36" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="J3" gate="G$1" pin="5"/>
<wire x1="27.94" y1="93.98" x2="35.56" y2="93.98" width="0.1524" layer="91"/>
<label x="35.56" y="93.98" size="1.778" layer="95"/>
</segment>
</net>
<net name="LIM" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="A3"/>
<wire x1="139.7" y1="83.82" x2="129.54" y2="83.82" width="0.1524" layer="91"/>
<label x="129.54" y="83.82" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U3" gate="C" pin="I0"/>
<wire x1="162.56" y1="134.62" x2="157.48" y2="134.62" width="0.1524" layer="91"/>
<wire x1="157.48" y1="134.62" x2="157.48" y2="132.08" width="0.1524" layer="91"/>
<pinref part="U3" gate="C" pin="I1"/>
<wire x1="157.48" y1="132.08" x2="157.48" y2="129.54" width="0.1524" layer="91"/>
<wire x1="157.48" y1="129.54" x2="162.56" y2="129.54" width="0.1524" layer="91"/>
<wire x1="157.48" y1="132.08" x2="149.86" y2="132.08" width="0.1524" layer="91"/>
<junction x="157.48" y="132.08"/>
<label x="149.86" y="132.08" size="1.778" layer="95"/>
</segment>
</net>
<net name="D0" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="P0"/>
<wire x1="165.1" y1="99.06" x2="177.8" y2="99.06" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="1"/>
<wire x1="205.74" y1="60.96" x2="177.8" y2="60.96" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D1" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="P1"/>
<wire x1="165.1" y1="96.52" x2="177.8" y2="96.52" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="3"/>
<wire x1="205.74" y1="58.42" x2="177.8" y2="58.42" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D2" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="P2"/>
<wire x1="165.1" y1="93.98" x2="177.8" y2="93.98" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="5"/>
<wire x1="205.74" y1="55.88" x2="177.8" y2="55.88" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D3" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="P3"/>
<wire x1="165.1" y1="91.44" x2="177.8" y2="91.44" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="7"/>
<wire x1="205.74" y1="53.34" x2="177.8" y2="53.34" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D4" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="P4"/>
<wire x1="165.1" y1="88.9" x2="177.8" y2="88.9" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="9"/>
<wire x1="205.74" y1="50.8" x2="177.8" y2="50.8" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D5" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="P5"/>
<wire x1="165.1" y1="86.36" x2="177.8" y2="86.36" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="11"/>
<wire x1="205.74" y1="48.26" x2="177.8" y2="48.26" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D6" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="P6"/>
<wire x1="165.1" y1="83.82" x2="177.8" y2="83.82" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="13"/>
<wire x1="205.74" y1="45.72" x2="177.8" y2="45.72" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D7" class="0">
<segment>
<pinref part="U2" gate="G$1" pin="P7"/>
<wire x1="165.1" y1="81.28" x2="177.8" y2="81.28" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J2" gate="G$1" pin="15"/>
<wire x1="205.74" y1="43.18" x2="177.8" y2="43.18" width="0.1524" layer="91"/>
</segment>
</net>
<net name="IRQ" class="0">
<segment>
<pinref part="J2" gate="G$1" pin="4"/>
<wire x1="226.06" y1="58.42" x2="236.22" y2="58.42" width="0.1524" layer="91"/>
<label x="236.22" y="58.42" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U3" gate="B" pin="O"/>
<wire x1="218.44" y1="157.48" x2="228.6" y2="157.48" width="0.1524" layer="91"/>
<label x="228.6" y="157.48" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U3" gate="D" pin="I0"/>
<wire x1="213.36" y1="119.38" x2="220.98" y2="119.38" width="0.1524" layer="91"/>
<label x="220.98" y="119.38" size="1.778" layer="95"/>
</segment>
</net>
<net name="EN" class="0">
<segment>
<pinref part="J2" gate="G$1" pin="6"/>
<wire x1="226.06" y1="55.88" x2="236.22" y2="55.88" width="0.1524" layer="91"/>
<label x="236.22" y="55.88" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U3" gate="A" pin="I1"/>
<wire x1="162.56" y1="154.94" x2="152.4" y2="154.94" width="0.1524" layer="91"/>
<label x="152.4" y="154.94" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U3" gate="D" pin="O"/>
<wire x1="193.04" y1="116.84" x2="182.88" y2="116.84" width="0.1524" layer="91"/>
<label x="182.88" y="116.84" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="R9" gate="G$1" pin="1"/>
<wire x1="231.14" y1="76.2" x2="223.52" y2="76.2" width="0.1524" layer="91"/>
<label x="223.52" y="76.2" size="1.778" layer="95"/>
</segment>
</net>
<net name="N$6" class="0">
<segment>
<pinref part="U3" gate="A" pin="O"/>
<wire x1="182.88" y1="157.48" x2="193.04" y2="157.48" width="0.1524" layer="91"/>
<wire x1="193.04" y1="157.48" x2="193.04" y2="160.02" width="0.1524" layer="91"/>
<pinref part="U3" gate="B" pin="I0"/>
<wire x1="193.04" y1="160.02" x2="198.12" y2="160.02" width="0.1524" layer="91"/>
<pinref part="U3" gate="B" pin="I1"/>
<wire x1="198.12" y1="154.94" x2="193.04" y2="154.94" width="0.1524" layer="91"/>
<wire x1="193.04" y1="154.94" x2="193.04" y2="157.48" width="0.1524" layer="91"/>
<junction x="193.04" y="157.48"/>
</segment>
</net>
<net name="N$8" class="0">
<segment>
<pinref part="U3" gate="C" pin="O"/>
<pinref part="R6" gate="G$1" pin="1"/>
<wire x1="182.88" y1="132.08" x2="231.14" y2="132.08" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N$9" class="0">
<segment>
<pinref part="R6" gate="G$1" pin="2"/>
<pinref part="Q1" gate="G$1" pin="B"/>
<wire x1="241.3" y1="132.08" x2="246.38" y2="132.08" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N$10" class="0">
<segment>
<pinref part="D1" gate="G$1" pin="C"/>
<pinref part="Q1" gate="G$1" pin="C"/>
<wire x1="251.46" y1="142.24" x2="251.46" y2="137.16" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N$11" class="0">
<segment>
<pinref part="D1" gate="G$1" pin="A"/>
<pinref part="R8" gate="G$1" pin="1"/>
<wire x1="251.46" y1="147.32" x2="251.46" y2="149.86" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N$12" class="0">
<segment>
<pinref part="R9" gate="G$1" pin="2"/>
<pinref part="Q2" gate="G$1" pin="G"/>
<wire x1="241.3" y1="76.2" x2="243.84" y2="76.2" width="0.1524" layer="91"/>
<pinref part="R10" gate="G$1" pin="2"/>
<wire x1="243.84" y1="76.2" x2="246.38" y2="76.2" width="0.1524" layer="91"/>
<wire x1="243.84" y1="76.2" x2="243.84" y2="73.66" width="0.1524" layer="91"/>
<junction x="243.84" y="76.2"/>
</segment>
</net>
<net name="LOAD" class="0">
<segment>
<pinref part="Q2" gate="G$1" pin="D"/>
<wire x1="251.46" y1="81.28" x2="251.46" y2="88.9" width="0.1524" layer="91"/>
<label x="251.46" y="88.9" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="J3" gate="G$1" pin="4"/>
<wire x1="27.94" y1="96.52" x2="35.56" y2="96.52" width="0.1524" layer="91"/>
<label x="35.56" y="96.52" size="1.778" layer="95"/>
</segment>
</net>
<net name="SIG_A" class="3">
<segment>
<pinref part="J3" gate="G$1" pin="1"/>
<wire x1="27.94" y1="104.14" x2="35.56" y2="104.14" width="0.1524" layer="91"/>
<label x="35.56" y="104.14" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="R2" gate="G$1" pin="1"/>
<wire x1="58.42" y1="53.34" x2="53.34" y2="53.34" width="0.1524" layer="91"/>
<label x="53.34" y="53.34" size="1.778" layer="95"/>
</segment>
</net>
<net name="SIG_B" class="0">
<segment>
<pinref part="J3" gate="G$1" pin="2"/>
<wire x1="27.94" y1="101.6" x2="35.56" y2="101.6" width="0.1524" layer="91"/>
<label x="35.56" y="101.6" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="R7" gate="G$1" pin="1"/>
<wire x1="104.14" y1="27.94" x2="99.06" y2="27.94" width="0.1524" layer="91"/>
<label x="99.06" y="27.94" size="1.778" layer="95"/>
</segment>
</net>
<net name="N$15" class="0">
<segment>
<pinref part="R2" gate="G$1" pin="2"/>
<pinref part="U4" gate="A" pin="+IN"/>
<wire x1="68.58" y1="53.34" x2="73.66" y2="53.34" width="0.1524" layer="91"/>
<pinref part="C4" gate="G$1" pin="1"/>
<wire x1="73.66" y1="53.34" x2="78.74" y2="53.34" width="0.1524" layer="91"/>
<wire x1="73.66" y1="53.34" x2="73.66" y2="48.26" width="0.1524" layer="91"/>
<junction x="73.66" y="53.34"/>
</segment>
</net>
<net name="N$16" class="0">
<segment>
<pinref part="U4" gate="A" pin="-IN"/>
<wire x1="78.74" y1="48.26" x2="78.74" y2="38.1" width="0.1524" layer="91"/>
<pinref part="R3" gate="G$1" pin="1"/>
<wire x1="78.74" y1="38.1" x2="81.28" y2="38.1" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N$18" class="0">
<segment>
<pinref part="R7" gate="G$1" pin="2"/>
<pinref part="U4" gate="B" pin="+IN"/>
<wire x1="114.3" y1="27.94" x2="119.38" y2="27.94" width="0.1524" layer="91"/>
</segment>
</net>
</nets>
</sheet>
<sheet>
<plain>
<text x="50.8" y="180.34" size="2.54" layer="97">Synthetic test circuit</text>
</plain>
<instances>
<instance part="FRAME101" gate="G$1" x="0" y="0" smashed="yes">
<attribute name="DRAWING_NAME" x="180.34" y="12.7" size="2.54" layer="94"/>
<attribute name="SHEET" x="180.34" y="2.54" size="2.54" layer="94"/>
<attribute name="LAST_DATE_TIME" x="228.6" y="2.54" size="2.54" layer="94"/>
</instance>
<instance part="J101" gate="G$1" x="20.32" y="157.48" smashed="yes" rot="MR0">
<attribute name="NAME" x="22.86" y="163.195" size="1.778" layer="95" rot="MR0"/>
<attribute name="VALUE" x="22.86" y="152.4" size="1.778" layer="96" rot="MR0"/>
</instance>
<instance part="D102" gate="G$1" x="40.64" y="160.02" smashed="yes">
<attribute name="NAME" x="38.1" y="161.925" size="1.778" layer="95"/>
<attribute name="VALUE" x="38.1" y="156.21" size="1.778" layer="96"/>
</instance>
<instance part="U101" gate="G$1" x="66.04" y="160.02" smashed="yes">
<attribute name="NAME" x="60.96" y="163.195" size="1.778" layer="95"/>
<attribute name="VALUE" x="60.96" y="154.305" size="1.778" layer="96"/>
</instance>
<instance part="C101" gate="G$1" x="50.8" y="152.4" smashed="yes" rot="R270">
<attribute name="NAME" x="52.959" y="154.94" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="46.99" y="154.94" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="C102" gate="G$1" x="81.28" y="152.4" smashed="yes" rot="R270">
<attribute name="NAME" x="83.439" y="154.94" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="77.47" y="154.94" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="L101" gate="G$1" x="106.68" y="160.02" smashed="yes">
<attribute name="NAME" x="102.87" y="161.5186" size="1.778" layer="95"/>
<attribute name="VALUE" x="102.87" y="156.718" size="1.778" layer="96"/>
</instance>
<instance part="C105" gate="G$1" x="121.92" y="152.4" smashed="yes" rot="R270">
<attribute name="NAME" x="124.079" y="154.94" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="118.11" y="154.94" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="U102" gate="G$1" x="152.4" y="88.9" smashed="yes">
<attribute name="NAME" x="144.78" y="102.235" size="1.778" layer="95"/>
<attribute name="VALUE" x="144.78" y="76.2" size="1.778" layer="96"/>
</instance>
<instance part="R101" gate="G$1" x="114.3" y="101.6" smashed="yes" rot="R90">
<attribute name="NAME" x="112.8014" y="97.79" size="1.778" layer="95" rot="R90"/>
<attribute name="VALUE" x="117.602" y="97.79" size="1.778" layer="96" rot="R90"/>
</instance>
<instance part="C103" gate="G$1" x="121.92" y="91.44" smashed="yes" rot="R270">
<attribute name="NAME" x="124.079" y="93.98" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="118.11" y="93.98" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="U103" gate="A" x="172.72" y="157.48" smashed="yes">
<attribute name="NAME" x="167.64" y="163.195" size="1.778" layer="95"/>
<attribute name="VALUE" x="167.64" y="149.86" size="1.778" layer="96"/>
</instance>
<instance part="U103" gate="B" x="208.28" y="157.48" smashed="yes">
<attribute name="NAME" x="203.2" y="163.195" size="1.778" layer="95"/>
<attribute name="VALUE" x="203.2" y="149.86" size="1.778" layer="96"/>
</instance>
<instance part="U103" gate="C" x="172.72" y="132.08" smashed="yes">
<attribute name="NAME" x="167.64" y="137.795" size="1.778" layer="95"/>
<attribute name="VALUE" x="167.64" y="124.46" size="1.778" layer="96"/>
</instance>
<instance part="U103" gate="D" x="203.2" y="116.84" smashed="yes" rot="MR0">
<attribute name="NAME" x="208.28" y="122.555" size="1.778" layer="95" rot="MR0"/>
<attribute name="VALUE" x="208.28" y="109.22" size="1.778" layer="96" rot="MR0"/>
</instance>
<instance part="U103" gate="P" x="101.6" y="132.08" smashed="yes">
<attribute name="NAME" x="100.33" y="130.81" size="1.778" layer="95"/>
</instance>
<instance part="R106" gate="G$1" x="236.22" y="132.08" smashed="yes">
<attribute name="NAME" x="232.41" y="133.5786" size="1.778" layer="95"/>
<attribute name="VALUE" x="232.41" y="128.778" size="1.778" layer="96"/>
</instance>
<instance part="Q101" gate="G$1" x="248.92" y="132.08" smashed="yes">
<attribute name="NAME" x="252.73" y="132.715" size="1.778" layer="95"/>
<attribute name="VALUE" x="252.73" y="130.175" size="1.778" layer="96"/>
</instance>
<instance part="D101" gate="G$1" x="251.46" y="144.78" smashed="yes" rot="R270">
<attribute name="NAME" x="254.635" y="147.32" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="247.65" y="147.32" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="R108" gate="G$1" x="251.46" y="154.94" smashed="yes" rot="R90">
<attribute name="NAME" x="249.9614" y="151.13" size="1.778" layer="95" rot="R90"/>
<attribute name="VALUE" x="254.762" y="151.13" size="1.778" layer="96" rot="R90"/>
</instance>
<instance part="R109" gate="G$1" x="236.22" y="76.2" smashed="yes">
<attribute name="NAME" x="232.41" y="77.6986" size="1.778" layer="95"/>
<attribute name="VALUE" x="232.41" y="72.898" size="1.778" layer="96"/>
</instance>
<instance part="R110" gate="G$1" x="243.84" y="68.58" smashed="yes" rot="R90">
<attribute name="NAME" x="242.3414" y="64.77" size="1.778" layer="95" rot="R90"/>
<attribute name="VALUE" x="247.142" y="64.77" size="1.778" layer="96" rot="R90"/>
</instance>
<instance part="Q102" gate="G$1" x="248.92" y="76.2" smashed="yes">
<attribute name="NAME" x="252.73" y="76.835" size="1.778" layer="95"/>
<attribute name="VALUE" x="252.73" y="74.295" size="1.778" layer="96"/>
</instance>
<instance part="J102" gate="G$1" x="215.9" y="50.8" smashed="yes">
<attribute name="NAME" x="210.82" y="64.135" size="1.778" layer="95"/>
<attribute name="VALUE" x="210.82" y="33.02" size="1.778" layer="96"/>
</instance>
<instance part="J103" gate="G$1" x="20.32" y="96.52" smashed="yes" rot="MR0">
<attribute name="NAME" x="22.86" y="107.315" size="1.778" layer="95" rot="MR0"/>
<attribute name="VALUE" x="22.86" y="86.36" size="1.778" layer="96" rot="MR0"/>
</instance>
<instance part="J104" gate="G$1" x="20.32" y="121.92" smashed="yes" rot="MR0">
<attribute name="NAME" x="22.86" y="132.715" size="1.778" layer="95" rot="MR0"/>
<attribute name="VALUE" x="22.86" y="111.76" size="1.778" layer="96" rot="MR0"/>
</instance>
<instance part="U104" gate="A" x="86.36" y="50.8" smashed="yes">
<attribute name="NAME" x="88.9" y="54.61" size="1.778" layer="95"/>
<attribute name="VALUE" x="88.9" y="45.72" size="1.778" layer="96"/>
</instance>
<instance part="U104" gate="B" x="127" y="25.4" smashed="yes">
<attribute name="NAME" x="129.54" y="29.21" size="1.778" layer="95"/>
<attribute name="VALUE" x="129.54" y="20.32" size="1.778" layer="96"/>
</instance>
<instance part="U104" gate="P" x="55.88" y="20.32" smashed="yes">
<attribute name="NAME" x="54.61" y="19.05" size="1.778" layer="95"/>
</instance>
<instance part="R102" gate="G$1" x="63.5" y="53.34" smashed="yes">
<attribute name="NAME" x="59.69" y="54.8386" size="1.778" layer="95"/>
<attribute name="VALUE" x="59.69" y="50.038" size="1.778" layer="96"/>
</instance>
<instance part="C104" gate="G$1" x="73.66" y="45.72" smashed="yes" rot="R270">
<attribute name="NAME" x="75.819" y="48.26" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="69.85" y="48.26" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="R103" gate="G$1" x="86.36" y="38.1" smashed="yes">
<attribute name="NAME" x="82.55" y="39.5986" size="1.778" layer="95"/>
<attribute name="VALUE" x="82.55" y="34.798" size="1.778" layer="96"/>
</instance>
<instance part="R107" gate="G$1" x="109.22" y="27.94" smashed="yes">
<attribute name="NAME" x="105.41" y="29.4386" size="1.778" layer="95"/>
<attribute name="VALUE" x="105.41" y="24.638" size="1.778" layer="96"/>
</instance>
<instance part="C106" gate="G$1" x="25.4" y="50.8" smashed="yes" rot="R270">
<attribute name="NAME" x="27.559" y="53.34" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="21.59" y="53.34" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="C107" gate="G$1" x="35.56" y="50.8" smashed="yes" rot="R270">
<attribute name="NAME" x="37.719" y="53.34" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="31.75" y="53.34" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="C108" gate="G$1" x="45.72" y="50.8" smashed="yes" rot="R270">
<attribute name="NAME" x="47.879" y="53.34" size="1.778" layer="95" rot="R270"/>
<attribute name="VALUE" x="41.91" y="53.34" size="1.778" layer="96" rot="R270"/>
</instance>
<instance part="H101" gate="G$1" x="12.7" y="177.8" smashed="yes">
<attribute name="NAME" x="10.16" y="180.34" size="1.778" layer="95"/>
</instance>
<instance part="H102" gate="G$1" x="30.48" y="177.8" smashed="yes">
<attribute name="NAME" x="27.94" y="180.34" size="1.778" layer="95"/>
</instance>
<instance part="GND101" gate="G$1" x="50.8" y="142.24" smashed="yes">
<attribute name="VALUE" x="48.26" y="139.7" size="1.778" layer="96"/>
</instance>
<instance part="GND102" gate="G$1" x="30.48" y="142.24" smashed="yes">
<attribute name="VALUE" x="27.94" y="139.7" size="1.778" layer="96"/>
</instance>
<instance part="GND103" gate="G$1" x="66.04" y="142.24" smashed="yes">
<attribute name="VALUE" x="63.5" y="139.7" size="1.778" layer="96"/>
</instance>
<instance part="GND104" gate="G$1" x="81.28" y="142.24" smashed="yes">
<attribute name="VALUE" x="78.74" y="139.7" size="1.778" layer="96"/>
</instance>
<instance part="GND105" gate="G$1" x="121.92" y="142.24" smashed="yes">
<attribute name="VALUE" x="119.38" y="139.7" size="1.778" layer="96"/>
</instance>
<instance part="GND106" gate="G$1" x="134.62" y="71.12" smashed="yes">
<attribute name="VALUE" x="132.08" y="68.58" size="1.778" layer="96"/>
</instance>
<instance part="GND107" gate="G$1" x="121.92" y="73.66" smashed="yes">
<attribute name="VALUE" x="119.38" y="71.12" size="1.778" layer="96"/>
</instance>
<instance part="GND108" gate="G$1" x="251.46" y="119.38" smashed="yes">
<attribute name="VALUE" x="248.92" y="116.84" size="1.778" layer="96"/>
</instance>
<instance part="GND109" gate="G$1" x="251.46" y="55.88" smashed="yes">
<attribute name="VALUE" x="248.92" y="53.34" size="1.778" layer="96"/>
</instance>
<instance part="GND110" gate="G$1" x="243.84" y="55.88" smashed="yes">
<attribute name="VALUE" x="241.3" y="53.34" size="1.778" layer="96"/>
</instance>
<instance part="GND111" gate="G$1" x="203.2" y="30.48" smashed="yes">
<attribute name="VALUE" x="200.66" y="27.94" size="1.778" layer="96"/>
</instance>
<instance part="GND112" gate="G$1" x="231.14" y="30.48" smashed="yes">
<attribute name="VALUE" x="228.6" y="27.94" size="1.778" layer="96"/>
</instance>
<instance part="GND113" gate="G$1" x="101.6" y="119.38" smashed="yes">
<attribute name="VALUE" x="99.06" y="116.84" size="1.778" layer="96"/>
</instance>
<instance part="GND114" gate="G$1" x="30.48" y="83.82" smashed="yes">
<attribute name="VALUE" x="27.94" y="81.28" size="1.778" layer="96"/>
</instance>
<instance part="GND115" gate="G$1" x="73.66" y="35.56" smashed="yes">
<attribute name="VALUE" x="71.12" y="33.02" size="1.778" layer="96"/>
</instance>
<instance part="GND116" gate="G$1" x="55.88" y="7.62" smashed="yes">
<attribute name="VALUE" x="53.34" y="5.08" size="1.778" layer="96"/>
</instance>
<instance part="GND117" gate="G$1" x="17.78" y="40.64" smashed="yes">
<attribute name="VALUE" x="15.24" y="38.1" size="1.778" layer="96"/>
</instance>
<instance part="GND118" gate="G$1" x="33.02" y="109.22" smashed="yes">
<attribute name="VALUE" x="30.48" y="106.68" size="1.778" layer="96"/>
</instance>
<instance part="P101" gate="G$1" x="88.9" y="162.56" smashed="yes">
<attribute name="VALUE" x="86.995" y="164.465" size="1.778" layer="96"/>
</instance>
<instance part="P102" gate="G$1" x="134.62" y="104.14" smashed="yes">
<attribute name="VALUE" x="132.715" y="106.045" size="1.778" layer="96"/>
</instance>
<instance part="P103" gate="G$1" x="114.3" y="111.76" smashed="yes">
<attribute name="VALUE" x="112.395" y="113.665" size="1.778" layer="96"/>
</instance>
<instance part="P104" gate="G$1" x="251.46" y="167.64" smashed="yes">
<attribute name="VALUE" x="249.555" y="169.545" size="1.778" layer="96"/>
</instance>
<instance part="P105" gate="G$1" x="101.6" y="144.78" smashed="yes">
<attribute name="VALUE" x="99.695" y="146.685" size="1.778" layer="96"/>
</instance>
<instance part="P106" gate="G$1" x="17.78" y="60.96" smashed="yes">
<attribute name="VALUE" x="15.875" y="62.865" size="1.778" layer="96"/>
</instance>
<instance part="P131" gate="G$1" x="116.84" y="162.56" smashed="yes">
<attribute name="VALUE" x="114.935" y="164.465" size="1.778" layer="96"/>
</instance>
<instance part="P132" gate="G$1" x="55.88" y="33.02" smashed="yes">
<attribute name="VALUE" x="53.975" y="34.925" size="1.778" layer="96"/>
</instance>
</instances>
<busses>
<bus name="D[0..7]">
<segment>
<wire x1="177.8" y1="104.14" x2="177.8" y2="43.18" width="0.762" layer="92"/>
<label x="177.8" y="106.68" size="1.778" layer="95"/>
</segment>
</bus>
</busses>
<nets>
<net name="VRAW100" class="1">
<segment>
<pinref part="J101" gate="G$1" pin="1"/>
<pinref part="D102" gate="G$1" pin="A"/>
<wire x1="27.94" y1="160.02" x2="38.1" y2="160.02" width="0.1524" layer="91"/>
</segment>
</net>
<net name="VIN100" class="1">
<segment>
<pinref part="D102" gate="G$1" pin="C"/>
<pinref part="U101" gate="G$1" pin="IN"/>
<wire x1="43.18" y1="160.02" x2="50.8" y2="160.02" width="0.1524" layer="91"/>
<pinref part="C101" gate="G$1" pin="+"/>
<wire x1="50.8" y1="160.02" x2="58.42" y2="160.02" width="0.1524" layer="91"/>
<wire x1="50.8" y1="160.02" x2="50.8" y2="154.94" width="0.1524" layer="91"/>
<junction x="50.8" y="160.02"/>
</segment>
</net>
<net name="GND" class="2">
<segment>
<pinref part="C101" gate="G$1" pin="-"/>
<pinref part="GND101" gate="G$1" pin="GND"/>
<wire x1="50.8" y1="149.86" x2="50.8" y2="144.78" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J101" gate="G$1" pin="2"/>
<wire x1="27.94" y1="157.48" x2="30.48" y2="157.48" width="0.1524" layer="91"/>
<pinref part="GND102" gate="G$1" pin="GND"/>
<wire x1="30.48" y1="157.48" x2="30.48" y2="144.78" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U101" gate="G$1" pin="GND"/>
<pinref part="GND103" gate="G$1" pin="GND"/>
<wire x1="66.04" y1="154.94" x2="66.04" y2="144.78" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="C102" gate="G$1" pin="2"/>
<pinref part="GND104" gate="G$1" pin="GND"/>
<wire x1="81.28" y1="149.86" x2="81.28" y2="144.78" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="C105" gate="G$1" pin="2"/>
<pinref part="GND105" gate="G$1" pin="GND"/>
<wire x1="121.92" y1="149.86" x2="121.92" y2="144.78" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U102" gate="G$1" pin="VSS"/>
<wire x1="139.7" y1="81.28" x2="134.62" y2="81.28" width="0.1524" layer="91"/>
<pinref part="GND106" gate="G$1" pin="GND"/>
<wire x1="134.62" y1="81.28" x2="134.62" y2="73.66" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="C103" gate="G$1" pin="2"/>
<pinref part="GND107" gate="G$1" pin="GND"/>
<wire x1="121.92" y1="88.9" x2="121.92" y2="76.2" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="19"/>
<wire x1="205.74" y1="38.1" x2="203.2" y2="38.1" width="0.1524" layer="91"/>
<pinref part="GND111" gate="G$1" pin="GND"/>
<wire x1="203.2" y1="38.1" x2="203.2" y2="33.02" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="8"/>
<wire x1="226.06" y1="53.34" x2="231.14" y2="53.34" width="0.1524" layer="91"/>
<pinref part="GND112" gate="G$1" pin="GND"/>
<wire x1="231.14" y1="53.34" x2="231.14" y2="50.8" width="0.1524" layer="91"/>
<pinref part="J102" gate="G$1" pin="10"/>
<wire x1="231.14" y1="50.8" x2="231.14" y2="48.26" width="0.1524" layer="91"/>
<wire x1="231.14" y1="48.26" x2="231.14" y2="45.72" width="0.1524" layer="91"/>
<wire x1="231.14" y1="45.72" x2="231.14" y2="43.18" width="0.1524" layer="91"/>
<wire x1="231.14" y1="43.18" x2="231.14" y2="40.64" width="0.1524" layer="91"/>
<wire x1="231.14" y1="40.64" x2="231.14" y2="38.1" width="0.1524" layer="91"/>
<wire x1="231.14" y1="38.1" x2="231.14" y2="33.02" width="0.1524" layer="91"/>
<wire x1="226.06" y1="50.8" x2="231.14" y2="50.8" width="0.1524" layer="91"/>
<junction x="231.14" y="50.8"/>
<pinref part="J102" gate="G$1" pin="12"/>
<wire x1="226.06" y1="48.26" x2="231.14" y2="48.26" width="0.1524" layer="91"/>
<junction x="231.14" y="48.26"/>
<pinref part="J102" gate="G$1" pin="14"/>
<wire x1="226.06" y1="45.72" x2="231.14" y2="45.72" width="0.1524" layer="91"/>
<junction x="231.14" y="45.72"/>
<pinref part="J102" gate="G$1" pin="16"/>
<wire x1="226.06" y1="43.18" x2="231.14" y2="43.18" width="0.1524" layer="91"/>
<junction x="231.14" y="43.18"/>
<pinref part="J102" gate="G$1" pin="18"/>
<wire x1="226.06" y1="40.64" x2="231.14" y2="40.64" width="0.1524" layer="91"/>
<junction x="231.14" y="40.64"/>
<pinref part="J102" gate="G$1" pin="20"/>
<wire x1="226.06" y1="38.1" x2="231.14" y2="38.1" width="0.1524" layer="91"/>
<junction x="231.14" y="38.1"/>
</segment>
<segment>
<pinref part="Q101" gate="G$1" pin="E"/>
<pinref part="GND108" gate="G$1" pin="GND"/>
<wire x1="251.46" y1="127" x2="251.46" y2="121.92" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U103" gate="P" pin="GND"/>
<pinref part="GND113" gate="G$1" pin="GND"/>
<wire x1="101.6" y1="124.46" x2="101.6" y2="121.92" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="R110" gate="G$1" pin="1"/>
<pinref part="GND110" gate="G$1" pin="GND"/>
<wire x1="243.84" y1="63.5" x2="243.84" y2="58.42" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="Q102" gate="G$1" pin="S"/>
<pinref part="GND109" gate="G$1" pin="GND"/>
<wire x1="251.46" y1="71.12" x2="251.46" y2="58.42" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J103" gate="G$1" pin="6"/>
<wire x1="27.94" y1="91.44" x2="30.48" y2="91.44" width="0.1524" layer="91"/>
<pinref part="GND114" gate="G$1" pin="GND"/>
<wire x1="30.48" y1="91.44" x2="30.48" y2="86.36" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J104" gate="G$1" pin="GND"/>
<wire x1="27.94" y1="116.84" x2="33.02" y2="116.84" width="0.1524" layer="91"/>
<pinref part="GND118" gate="G$1" pin="GND"/>
<wire x1="33.02" y1="116.84" x2="33.02" y2="111.76" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="C104" gate="G$1" pin="2"/>
<pinref part="GND115" gate="G$1" pin="GND"/>
<wire x1="73.66" y1="43.18" x2="73.66" y2="38.1" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U104" gate="P" pin="GND"/>
<pinref part="GND116" gate="G$1" pin="GND"/>
<wire x1="55.88" y1="12.7" x2="55.88" y2="10.16" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="C106" gate="G$1" pin="2"/>
<wire x1="25.4" y1="48.26" x2="25.4" y2="43.18" width="0.1524" layer="91"/>
<wire x1="25.4" y1="43.18" x2="35.56" y2="43.18" width="0.1524" layer="91"/>
<pinref part="C108" gate="G$1" pin="2"/>
<wire x1="35.56" y1="43.18" x2="45.72" y2="43.18" width="0.1524" layer="91"/>
<wire x1="45.72" y1="43.18" x2="45.72" y2="48.26" width="0.1524" layer="91"/>
<pinref part="C107" gate="G$1" pin="2"/>
<wire x1="35.56" y1="48.26" x2="35.56" y2="43.18" width="0.1524" layer="91"/>
<junction x="35.56" y="43.18"/>
<pinref part="GND117" gate="G$1" pin="GND"/>
<wire x1="25.4" y1="43.18" x2="17.78" y2="43.18" width="0.1524" layer="91"/>
<junction x="25.4" y="43.18"/>
</segment>
</net>
<net name="VCC" class="1">
<segment>
<pinref part="U101" gate="G$1" pin="OUT"/>
<pinref part="P101" gate="G$1" pin="VCC"/>
<wire x1="73.66" y1="160.02" x2="81.28" y2="160.02" width="0.1524" layer="91"/>
<pinref part="C102" gate="G$1" pin="1"/>
<wire x1="81.28" y1="160.02" x2="88.9" y2="160.02" width="0.1524" layer="91"/>
<wire x1="81.28" y1="160.02" x2="81.28" y2="154.94" width="0.1524" layer="91"/>
<junction x="81.28" y="160.02"/>
<pinref part="L101" gate="G$1" pin="1"/>
<wire x1="88.9" y1="160.02" x2="101.6" y2="160.02" width="0.1524" layer="91"/>
<junction x="88.9" y="160.02"/>
</segment>
<segment>
<pinref part="U102" gate="G$1" pin="VDD"/>
<wire x1="139.7" y1="99.06" x2="134.62" y2="99.06" width="0.1524" layer="91"/>
<pinref part="P102" gate="G$1" pin="VCC"/>
<wire x1="134.62" y1="99.06" x2="134.62" y2="101.6" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="R101" gate="G$1" pin="2"/>
<pinref part="P103" gate="G$1" pin="VCC"/>
<wire x1="114.3" y1="106.68" x2="114.3" y2="109.22" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="17"/>
<wire x1="205.74" y1="40.64" x2="195.58" y2="40.64" width="0.1524" layer="91"/>
<label x="195.58" y="40.64" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="R108" gate="G$1" pin="2"/>
<pinref part="P104" gate="G$1" pin="VCC"/>
<wire x1="251.46" y1="160.02" x2="251.46" y2="165.1" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U103" gate="P" pin="VCC"/>
<pinref part="P105" gate="G$1" pin="VCC"/>
<wire x1="101.6" y1="139.7" x2="101.6" y2="142.24" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J104" gate="G$1" pin="+V"/>
<wire x1="27.94" y1="129.54" x2="38.1" y2="129.54" width="0.1524" layer="91"/>
<label x="38.1" y="129.54" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="C106" gate="G$1" pin="1"/>
<wire x1="25.4" y1="53.34" x2="25.4" y2="58.42" width="0.1524" layer="91"/>
<wire x1="25.4" y1="58.42" x2="35.56" y2="58.42" width="0.1524" layer="91"/>
<pinref part="C108" gate="G$1" pin="1"/>
<wire x1="35.56" y1="58.42" x2="45.72" y2="58.42" width="0.1524" layer="91"/>
<wire x1="45.72" y1="58.42" x2="45.72" y2="53.34" width="0.1524" layer="91"/>
<pinref part="C107" gate="G$1" pin="1"/>
<wire x1="35.56" y1="53.34" x2="35.56" y2="58.42" width="0.1524" layer="91"/>
<junction x="35.56" y="58.42"/>
<pinref part="P106" gate="G$1" pin="VCC"/>
<wire x1="25.4" y1="58.42" x2="17.78" y2="58.42" width="0.1524" layer="91"/>
<junction x="25.4" y="58.42"/>
</segment>
</net>
<net name="+3V3" class="1">
<segment>
<pinref part="L101" gate="G$1" pin="2"/>
<pinref part="P131" gate="G$1" pin="+3V3"/>
<wire x1="111.76" y1="160.02" x2="116.84" y2="160.02" width="0.1524" layer="91"/>
<wire x1="116.84" y1="160.02" x2="121.92" y2="160.02" width="0.1524" layer="91"/>
<junction x="116.84" y="160.02"/>
<pinref part="C105" gate="G$1" pin="1"/>
<wire x1="121.92" y1="160.02" x2="121.92" y2="154.94" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="U104" gate="P" pin="VCC"/>
<pinref part="P132" gate="G$1" pin="+3V3"/>
<wire x1="55.88" y1="27.94" x2="55.88" y2="30.48" width="0.1524" layer="91"/>
</segment>
</net>
<net name="RST" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="RST"/>
<pinref part="R101" gate="G$1" pin="1"/>
<wire x1="139.7" y1="96.52" x2="121.92" y2="96.52" width="0.1524" layer="91"/>
<pinref part="C103" gate="G$1" pin="1"/>
<wire x1="121.92" y1="96.52" x2="114.3" y2="96.52" width="0.1524" layer="91"/>
<wire x1="121.92" y1="96.52" x2="121.92" y2="93.98" width="0.1524" layer="91"/>
<junction x="121.92" y="96.52"/>
<label x="129.54" y="96.52" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U103" gate="D" pin="I1"/>
<wire x1="213.36" y1="114.3" x2="220.98" y2="114.3" width="0.1524" layer="91"/>
<label x="220.98" y="114.3" size="1.778" layer="95"/>
</segment>
</net>
<net name="CLK" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="CLK"/>
<wire x1="139.7" y1="93.98" x2="129.54" y2="93.98" width="0.1524" layer="91"/>
<label x="129.54" y="93.98" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="2"/>
<wire x1="226.06" y1="60.96" x2="236.22" y2="60.96" width="0.1524" layer="91"/>
<label x="236.22" y="60.96" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U103" gate="A" pin="I0"/>
<wire x1="162.56" y1="160.02" x2="152.4" y2="160.02" width="0.1524" layer="91"/>
<label x="152.4" y="160.02" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="J103" gate="G$1" pin="3"/>
<wire x1="27.94" y1="99.06" x2="35.56" y2="99.06" width="0.1524" layer="91"/>
<label x="35.56" y="99.06" size="1.778" layer="95"/>
</segment>
</net>
<net name="SENSE0" class="3">
<segment>
<pinref part="U102" gate="G$1" pin="A0"/>
<wire x1="139.7" y1="91.44" x2="129.54" y2="91.44" width="0.1524" layer="91"/>
<label x="129.54" y="91.44" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U104" gate="A" pin="OUT"/>
<wire x1="93.98" y1="50.8" x2="96.52" y2="50.8" width="0.1524" layer="91"/>
<label x="101.6" y="50.8" size="1.778" layer="95"/>
<pinref part="R103" gate="G$1" pin="2"/>
<wire x1="96.52" y1="50.8" x2="101.6" y2="50.8" width="0.1524" layer="91"/>
<wire x1="91.44" y1="38.1" x2="96.52" y2="38.1" width="0.1524" layer="91"/>
<wire x1="96.52" y1="38.1" x2="96.52" y2="50.8" width="0.1524" layer="91"/>
<junction x="96.52" y="50.8"/>
</segment>
</net>
<net name="SENSE1" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="A1"/>
<wire x1="139.7" y1="88.9" x2="129.54" y2="88.9" width="0.1524" layer="91"/>
<label x="129.54" y="88.9" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U104" gate="B" pin="OUT"/>
<wire x1="134.62" y1="25.4" x2="139.7" y2="25.4" width="0.1524" layer="91"/>
<label x="144.78" y="25.4" size="1.778" layer="95"/>
<pinref part="U104" gate="B" pin="-IN"/>
<wire x1="139.7" y1="25.4" x2="144.78" y2="25.4" width="0.1524" layer="91"/>
<wire x1="119.38" y1="22.86" x2="116.84" y2="22.86" width="0.1524" layer="91"/>
<wire x1="116.84" y1="22.86" x2="116.84" y2="15.24" width="0.1524" layer="91"/>
<wire x1="116.84" y1="15.24" x2="139.7" y2="15.24" width="0.1524" layer="91"/>
<wire x1="139.7" y1="15.24" x2="139.7" y2="25.4" width="0.1524" layer="91"/>
<junction x="139.7" y="25.4"/>
</segment>
</net>
<net name="IN2" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="A2"/>
<wire x1="139.7" y1="86.36" x2="129.54" y2="86.36" width="0.1524" layer="91"/>
<label x="129.54" y="86.36" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="J103" gate="G$1" pin="5"/>
<wire x1="27.94" y1="93.98" x2="35.56" y2="93.98" width="0.1524" layer="91"/>
<label x="35.56" y="93.98" size="1.778" layer="95"/>
</segment>
</net>
<net name="LIM" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="A3"/>
<wire x1="139.7" y1="83.82" x2="129.54" y2="83.82" width="0.1524" layer="91"/>
<label x="129.54" y="83.82" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U103" gate="C" pin="I0"/>
<wire x1="162.56" y1="134.62" x2="157.48" y2="134.62" width="0.1524" layer="91"/>
<wire x1="157.48" y1="134.62" x2="157.48" y2="132.08" width="0.1524" layer="91"/>
<pinref part="U103" gate="C" pin="I1"/>
<wire x1="157.48" y1="132.08" x2="157.48" y2="129.54" width="0.1524" layer="91"/>
<wire x1="157.48" y1="129.54" x2="162.56" y2="129.54" width="0.1524" layer="91"/>
<wire x1="157.48" y1="132.08" x2="149.86" y2="132.08" width="0.1524" layer="91"/>
<junction x="157.48" y="132.08"/>
<label x="149.86" y="132.08" size="1.778" layer="95"/>
</segment>
</net>
<net name="D0" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="P0"/>
<wire x1="165.1" y1="99.06" x2="177.8" y2="99.06" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="1"/>
<wire x1="205.74" y1="60.96" x2="177.8" y2="60.96" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D1" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="P1"/>
<wire x1="165.1" y1="96.52" x2="177.8" y2="96.52" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="3"/>
<wire x1="205.74" y1="58.42" x2="177.8" y2="58.42" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D2" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="P2"/>
<wire x1="165.1" y1="93.98" x2="177.8" y2="93.98" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="5"/>
<wire x1="205.74" y1="55.88" x2="177.8" y2="55.88" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D3" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="P3"/>
<wire x1="165.1" y1="91.44" x2="177.8" y2="91.44" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="7"/>
<wire x1="205.74" y1="53.34" x2="177.8" y2="53.34" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D4" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="P4"/>
<wire x1="165.1" y1="88.9" x2="177.8" y2="88.9" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="9"/>
<wire x1="205.74" y1="50.8" x2="177.8" y2="50.8" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D5" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="P5"/>
<wire x1="165.1" y1="86.36" x2="177.8" y2="86.36" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="11"/>
<wire x1="205.74" y1="48.26" x2="177.8" y2="48.26" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D6" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="P6"/>
<wire x1="165.1" y1="83.82" x2="177.8" y2="83.82" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="13"/>
<wire x1="205.74" y1="45.72" x2="177.8" y2="45.72" width="0.1524" layer="91"/>
</segment>
</net>
<net name="D7" class="0">
<segment>
<pinref part="U102" gate="G$1" pin="P7"/>
<wire x1="165.1" y1="81.28" x2="177.8" y2="81.28" width="0.1524" layer="91"/>
</segment>
<segment>
<pinref part="J102" gate="G$1" pin="15"/>
<wire x1="205.74" y1="43.18" x2="177.8" y2="43.18" width="0.1524" layer="91"/>
</segment>
</net>
<net name="IRQ" class="0">
<segment>
<pinref part="J102" gate="G$1" pin="4"/>
<wire x1="226.06" y1="58.42" x2="236.22" y2="58.42" width="0.1524" layer="91"/>
<label x="236.22" y="58.42" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U103" gate="B" pin="O"/>
<wire x1="218.44" y1="157.48" x2="228.6" y2="157.48" width="0.1524" layer="91"/>
<label x="228.6" y="157.48" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U103" gate="D" pin="I0"/>
<wire x1="213.36" y1="119.38" x2="220.98" y2="119.38" width="0.1524" layer="91"/>
<label x="220.98" y="119.38" size="1.778" layer="95"/>
</segment>
</net>
<net name="EN" class="0">
<segment>
<pinref part="J102" gate="G$1" pin="6"/>
<wire x1="226.06" y1="55.88" x2="236.22" y2="55.88" width="0.1524" layer="91"/>
<label x="236.22" y="55.88" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U103" gate="A" pin="I1"/>
<wire x1="162.56" y1="154.94" x2="152.4" y2="154.94" width="0.1524" layer="91"/>
<label x="152.4" y="154.94" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="U103" gate="D" pin="O"/>
<wire x1="193.04" y1="116.84" x2="182.88" y2="116.84" width="0.1524" layer="91"/>
<label x="182.88" y="116.84" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="R109" gate="G$1" pin="1"/>
<wire x1="231.14" y1="76.2" x2="223.52" y2="76.2" width="0.1524" layer="91"/>
<label x="223.52" y="76.2" size="1.778" layer="95"/>
</segment>
</net>
<net name="N$106" class="0">
<segment>
<pinref part="U103" gate="A" pin="O"/>
<wire x1="182.88" y1="157.48" x2="193.04" y2="157.48" width="0.1524" layer="91"/>
<wire x1="193.04" y1="157.48" x2="193.04" y2="160.02" width="0.1524" layer="91"/>
<pinref part="U103" gate="B" pin="I0"/>
<wire x1="193.04" y1="160.02" x2="198.12" y2="160.02" width="0.1524" layer="91"/>
<pinref part="U103" gate="B" pin="I1"/>
<wire x1="198.12" y1="154.94" x2="193.04" y2="154.94" width="0.1524" layer="91"/>
<wire x1="193.04" y1="154.94" x2="193.04" y2="157.48" width="0.1524" layer="91"/>
<junction x="193.04" y="157.48"/>
</segment>
</net>
<net name="N$108" class="0">
<segment>
<pinref part="U103" gate="C" pin="O"/>
<pinref part="R106" gate="G$1" pin="1"/>
<wire x1="182.88" y1="132.08" x2="231.14" y2="132.08" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N$109" class="0">
<segment>
<pinref part="R106" gate="G$1" pin="2"/>
<pinref part="Q101" gate="G$1" pin="B"/>
<wire x1="241.3" y1="132.08" x2="246.38" y2="132.08" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N$110" class="0">
<segment>
<pinref part="D101" gate="G$1" pin="C"/>
<pinref part="Q101" gate="G$1" pin="C"/>
<wire x1="251.46" y1="142.24" x2="251.46" y2="137.16" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N$111" class="0">
<segment>
<pinref part="D101" gate="G$1" pin="A"/>
<pinref part="R108" gate="G$1" pin="1"/>
<wire x1="251.46" y1="147.32" x2="251.46" y2="149.86" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N$112" class="0">
<segment>
<pinref part="R109" gate="G$1" pin="2"/>
<pinref part="Q102" gate="G$1" pin="G"/>
<wire x1="241.3" y1="76.2" x2="243.84" y2="76.2" width="0.1524" layer="91"/>
<pinref part="R110" gate="G$1" pin="2"/>
<wire x1="243.84" y1="76.2" x2="246.38" y2="76.2" width="0.1524" layer="91"/>
<wire x1="243.84" y1="76.2" x2="243.84" y2="73.66" width="0.1524" layer="91"/>
<junction x="243.84" y="76.2"/>
</segment>
</net>
<net name="LOAD" class="0">
<segment>
<pinref part="Q102" gate="G$1" pin="D"/>
<wire x1="251.46" y1="81.28" x2="251.46" y2="88.9" width="0.1524" layer="91"/>
<label x="251.46" y="88.9" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="J103" gate="G$1" pin="4"/>
<wire x1="27.94" y1="96.52" x2="35.56" y2="96.52" width="0.1524" layer="91"/>
<label x="35.56" y="96.52" size="1.778" layer="95"/>
</segment>
</net>
<net name="SIG_A" class="3">
<segment>
<pinref part="J103" gate="G$1" pin="1"/>
<wire x1="27.94" y1="104.14" x2="35.56" y2="104.14" width="0.1524" layer="91"/>
<label x="35.56" y="104.14" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="R102" gate="G$1" pin="1"/>
<wire x1="58.42" y1="53.34" x2="53.34" y2="53.34" width="0.1524" layer="91"/>
<label x="53.34" y="53.34" size="1.778" layer="95"/>
</segment>
</net>
<net name="SIG_B" class="0">
<segment>
<pinref part="J103" gate="G$1" pin="2"/>
<wire x1="27.94" y1="101.6" x2="35.56" y2="101.6" width="0.1524" layer="91"/>
<label x="35.56" y="101.6" size="1.778" layer="95"/>
</segment>
<segment>
<pinref part="R107" gate="G$1" pin="1"/>
<wire x1="104.14" y1="27.94" x2="99.06" y2="27.94" width="0.1524" layer="91"/>
<label x="99.06" y="27.94" size="1.778" layer="95"/>
</segment>
</net>
<net name="N$115" class="0">
<segment>
<pinref part="R102" gate="G$1" pin="2"/>
<pinref part="U104" gate="A" pin="+IN"/>
<wire x1="68.58" y1="53.34" x2="73.66" y2="53.34" width="0.1524" layer="91"/>
<pinref part="C104" gate="G$1" pin="1"/>
<wire x1="73.66" y1="53.34" x2="78.74" y2="53.34" width="0.1524" layer="91"/>
<wire x1="73.66" y1="53.34" x2="73.66" y2="48.26" width="0.1524" layer="91"/>
<junction x="73.66" y="53.34"/>
</segment>
</net>
<net name="N$116" class="0">
<segment>
<pinref part="U104" gate="A" pin="-IN"/>
<wire x1="78.74" y1="48.26" x2="78.74" y2="38.1" width="0.1524" layer="91"/>
<pinref part="R103" gate="G$1" pin="1"/>
<wire x1="78.74" y1="38.1" x2="81.28" y2="38.1" width="0.1524" layer="91"/>
</segment>
</net>
<net name="N$118" class="0">
<segment>
<pinref part="R107" gate="G$1" pin="2"/>
<pinref part="U104" gate="B" pin="+IN"/>
<wire x1="114.3" y1="27.94" x2="119.38" y2="27.94" width="0.1524" layer="91"/>
</segment>
</net>
</nets>
</sheet>
</sheets>
</schematic>
</drawing>
</eagle>

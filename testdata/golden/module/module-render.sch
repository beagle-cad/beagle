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
<layer number="88" name="SimResults" color="9" fill="1" visible="yes" active="yes"/>
<layer number="89" name="SimProbes" color="9" fill="1" visible="yes" active="yes"/>
<layer number="90" name="Modules" color="5" fill="1" visible="yes" active="yes"/>
<layer number="91" name="Nets" color="2" fill="1" visible="yes" active="yes"/>
<layer number="92" name="Busses" color="1" fill="1" visible="yes" active="yes"/>
<layer number="93" name="Pins" color="2" fill="1" visible="yes" active="yes"/>
<layer number="94" name="Symbols" color="4" fill="1" visible="yes" active="yes"/>
<layer number="95" name="Names" color="7" fill="1" visible="yes" active="yes"/>
<layer number="96" name="Values" color="7" fill="1" visible="yes" active="yes"/>
<layer number="97" name="Info" color="7" fill="1" visible="yes" active="yes"/>
<layer number="98" name="Guide" color="6" fill="1" visible="yes" active="yes"/>
</layers>
<schematic xreflabel="%F%N/%S.%C%R" xrefpart="/%S.%C%R">
<libraries>
</libraries>
<attributes>
</attributes>
<variantdefs>
</variantdefs>
<classes>
<class number="0" name="default" width="0" drill="0">
</class>
</classes>
<modules>
<module name="AMP" prefix="" dx="30.48" dy="20.32">
<ports>
<port name="A" side="left" coord="5.08" direction="in"/>
<port name="B" side="left" coord="0" direction="out"/>
<port name="C" side="left" coord="-5.08" direction="io"/>
<port name="D" side="right" coord="5.08" direction="oc"/>
<port name="E" side="right" coord="0" direction="hiz"/>
<port name="F" side="right" coord="-5.08" direction="pas"/>
<port name="G" side="top" coord="-7.62" direction="pwr"/>
<port name="H" side="top" coord="7.62" direction="nc"/>
<port name="LONGNAME" side="bottom" coord="0" direction="in"/>
<port name="K" side="bottom" coord="10.16" direction="out"/>
</ports>
<variantdefs>
</variantdefs>
<parts>
</parts>
<sheets>
<sheet>
<plain>
</plain>
<instances>
</instances>
<busses>
</busses>
<nets>
</nets>
</sheet>
</sheets>
</module>
</modules>
<parts>
</parts>
<sheets>
<sheet>
<plain>
</plain>
<moduleinsts>
<moduleinst name="AMP1" module="AMP" x="0" y="0">
<attribute name="NAME" x="0" y="0" size="2.032" layer="95" align="bottom-center"/>
</moduleinst>
<moduleinst name="AMP2" module="AMP" x="101.6" y="0" rot="R90">
<attribute name="NAME" x="101.6" y="0" size="2.032" layer="95" rot="R90" align="bottom-center"/>
</moduleinst>
<moduleinst name="AMP3" module="AMP" x="0" y="-63.5" rot="MR0">
<attribute name="NAME" x="0" y="-63.5" size="2.032" layer="95" rot="MR0" align="bottom-center"/>
</moduleinst>
</moduleinsts>
<instances>
</instances>
<busses>
</busses>
<nets>
</nets>
</sheet>
</sheets>
</schematic>
</drawing>
</eagle>

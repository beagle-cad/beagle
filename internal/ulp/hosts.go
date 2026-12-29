package ulp

// Optional host interfaces. A builtin that needs the program's
// surroundings type-asserts Interp.Host to one of these; a host that
// doesn't implement one gets a sensible stand-in (see each builtin).

// ConfigHost keeps cfgget/cfgset values (Eagle keeps them in its settings).
// Keys come with their prefix: "ULP:name" for a ULP's parameters (the
// prefix is optional in the ULP's call) and "EAGLE:name" for the
// program's own settings.
type ConfigHost interface {
	CfgGet(key string) (string, bool)
	CfgSet(key, value string)
}

// StatusHost shows status() messages in the editor's status bar.
type StatusHost interface {
	Status(msg string)
}

// SystemHost runs system() commands (the user interface asks first, as
// Eagle does).
type SystemHost interface {
	System(command string) int
}

// WarningHost shows the warnings Eagle gives in a message box while the
// program goes on: a file error after fileerror() was called, an error in
// the XML code given to an XML function.
type WarningHost interface {
	Warning(msg string)
}

// warn passes a warning to the host, if it shows them.
func warn(in *Interp, msg string) {
	if h, ok := in.Host.(WarningHost); ok {
		h.Warning(msg)
	}
}

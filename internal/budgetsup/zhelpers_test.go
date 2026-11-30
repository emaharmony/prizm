package budgetsup

import "os"

func writeFile(p string, b []byte) error    { return os.WriteFile(p, b, 0o600) }
func osRemove(p string) error               { return os.Remove(p) }
func osMkdir(p string, m os.FileMode) error { return os.Mkdir(p, m) }

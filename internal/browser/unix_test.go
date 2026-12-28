package browser

import "runtime"

func runtimeHasUnixPermissions() bool { return runtime.GOOS != "windows" }

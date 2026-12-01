package server

// requirePrivateDir accepts every directory on Windows, where the socket's access is its directory's ACL.
func requirePrivateDir(string) error { return nil }

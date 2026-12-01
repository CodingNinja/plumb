package service

import "plumb.app/backend/internal/service/findings"

func init() { Register(findings.Contributions()...) }

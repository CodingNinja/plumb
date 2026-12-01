package service

import "plumb.app/backend/internal/service/ledgerio"

func init() { Register(ledgerio.Contributions()...) }

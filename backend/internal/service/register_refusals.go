package service

import "plumb.app/backend/internal/service/refusals"

func init() { Register(refusals.Contributions()...) }

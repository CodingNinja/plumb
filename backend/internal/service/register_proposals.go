package service

import "plumb.app/backend/internal/service/proposals"

func init() { Register(proposals.Contributions()...) }

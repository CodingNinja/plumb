package service

import "plumb.app/backend/internal/service/briefing"

func init() { Register(briefing.Contributions()...) }

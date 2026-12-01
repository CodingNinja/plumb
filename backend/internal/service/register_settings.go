package service

import "plumb.app/backend/internal/service/settings"

func init() { Register(settings.Contributions()...) }

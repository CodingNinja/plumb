package service

import "plumb.app/backend/internal/service/privacy"

func init() { Register(privacy.Contributions()...) }

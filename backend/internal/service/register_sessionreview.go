package service

import "plumb.app/backend/internal/service/sessionreview"

func init() { Register(sessionreview.Contributions()...) }

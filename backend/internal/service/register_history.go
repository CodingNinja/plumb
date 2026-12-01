package service

import "plumb.app/backend/internal/service/history"

func init() { Register(history.Contributions()...) }

package service

import "plumb.app/backend/internal/service/annotations"

func init() { Register(annotations.Contributions()...) }

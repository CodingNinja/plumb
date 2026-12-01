package service

import "plumb.app/backend/internal/service/docs"

func init() { Register(docs.Contributions()...) }

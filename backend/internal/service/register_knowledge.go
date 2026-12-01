package service

import "plumb.app/backend/internal/service/knowledge"

func init() { Register(knowledge.Contributions()...) }

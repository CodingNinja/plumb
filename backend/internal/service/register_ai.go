package service

import "plumb.app/backend/internal/service/ai"

func init() { Register(ai.Contributions()...) }

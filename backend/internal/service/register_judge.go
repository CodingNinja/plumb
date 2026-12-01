package service

import "plumb.app/backend/internal/service/judge"

func init() { Register(judge.Contributions()...) }

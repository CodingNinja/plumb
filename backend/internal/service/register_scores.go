package service

import "plumb.app/backend/internal/service/scores"

func init() { Register(scores.Contributions()...) }

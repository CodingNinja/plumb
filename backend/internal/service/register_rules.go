package service

import "plumb.app/backend/internal/service/rules"

func init() { Register(rules.Contributions()...) }

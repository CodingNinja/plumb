package service

import "plumb.app/backend/internal/service/claims"

func init() { Register(claims.Contributions()...) }

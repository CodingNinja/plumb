package service

import "plumb.app/backend/internal/service/links"

func init() { Register(links.Contributions()...) }

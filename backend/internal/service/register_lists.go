package service

import "plumb.app/backend/internal/service/lists"

func init() { Register(lists.Contributions()...) }

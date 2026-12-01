package service

import "plumb.app/backend/internal/service/render"

func init() { Register(render.Contributions()...) }

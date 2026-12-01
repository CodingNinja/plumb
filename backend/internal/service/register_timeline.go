package service

import "plumb.app/backend/internal/service/timeline"

func init() { Register(timeline.Contributions()...) }

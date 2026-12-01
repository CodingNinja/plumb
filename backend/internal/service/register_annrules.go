package service

import "plumb.app/backend/internal/service/annrules"

func init() { Register(annrules.Contributions()...) }

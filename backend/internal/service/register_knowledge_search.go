package service

import "plumb.app/backend/internal/service/knowledgesearch"

func init() { Register(knowledgesearch.Contributions()...) }

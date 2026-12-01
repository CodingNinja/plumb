package service

import "plumb.app/backend/internal/service/notifications"

func init() { Register(notifications.Contributions()...) }

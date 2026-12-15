package follow

import "time"

type Follow struct {
	ID        uint `gorm:"primaryKey"`
	UserID    uint `gorm:"not null;uniqueIndex:uk_follow"`
	TargetID  uint `gorm:"not null;uniqueIndex:uk_follow"`
	CreatedAt time.Time
}

type Fan struct {
	ID        uint `gorm:"primaryKey"`
	UserID    uint `gorm:"not null;uniqueIndex:uk_fan"`
	FanID     uint `gorm:"not null;uniqueIndex:uk_fan"`
	CreatedAt time.Time
}

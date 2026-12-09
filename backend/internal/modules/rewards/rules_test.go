package rewards

import "testing"

func TestDefaultIncentiveThresholds(t *testing.T) {
	rules := Defaults()
	if rules.HotThreshold != 1000 || rules.VolumeAward(30) != "8000" || rules.VolumeAward(29) != "2000" || rules.VolumeAward(9) != "0" {
		t.Fatal("月榜应使用确认的爆款门槛，接单奖励只取最高档")
	}
}

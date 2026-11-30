package enum

type CreativeDifficulty string

const (
	CreativeEasy   CreativeDifficulty = "easy"
	CreativeMedium CreativeDifficulty = "medium"
	CreativeHard   CreativeDifficulty = "hard"
)

func (CreativeDifficulty) Values() []string {
	return []string{string(CreativeEasy), string(CreativeMedium), string(CreativeHard)}
}

func (d CreativeDifficulty) Label() string {
	switch d {
	case CreativeEasy:
		return "简单"
	case CreativeMedium:
		return "中等"
	case CreativeHard:
		return "较难"
	}

	return ""
}

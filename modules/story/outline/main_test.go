package outline

import (
	"cmp"
	"os"
	"testing"

	"github.com/egoist/mygo/i18n"
	"writer/internal/testtmp"
)

func TestMain(m *testing.M) {
	i18n.SetLocaleFunc(testLocale)
	testtmp.Main(m)
}

func testLocale() string { return cmp.Or(os.Getenv("MYGO_LOCALE"), "zh-Hans") }

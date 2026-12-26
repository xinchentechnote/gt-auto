//go:build fbsdk

package codec_test

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/gt-auto/pkg/codec"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

func TestFcounterFixtureFields(t *testing.T) {
	const dir = "../testcase/testdata/"
	for suffix, name := range map[string]string{"": "fcounter", "-szse": "fcounter_szse", "-dual": "fcounter_dual"} {
		t.Run(name, func(t *testing.T) {
			cfg, err := config.ParseConfig(dir + "gw-auto-fcounter" + suffix + ".toml")
			require.NoError(t, err)
			cfg.InitConfigMap()
			cases, err := testcase.LoadTestCases(dir + name + "_test_case.csv")
			require.NoError(t, err)
			for _, tc := range cases {
				for _, s := range tc.Steps {
					require.Empty(t, s.SkipReason)
					c, err := codec.GetDefaultMessageCodecFactory().GetCodec(cfg.SimulatorMap[s.TestTool].Protocol)
					require.NoError(t, err)
					data := maps.Clone(s.TestDatas)
					data["MsgType"] = s.MsgType
					_, err = c.JSONToStruct(data)
					require.NoError(t, err, "%s/%s", tc.CaseID, s.StepID)
				}
			}
		})
	}
	_, err := (&codec.FbsdkMessageCodec{}).JSONToStruct(map[string]any{"MsgType": "64", "PriceMantisa": "123"})
	require.ErrorContains(t, err, "PriceMantisa")
}

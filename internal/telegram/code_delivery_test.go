package telegram

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestCodeDeliveryFromSentType(t *testing.T) {
	cases := []struct {
		typeClass tg.AuthSentCodeTypeClass
		want      CodeDelivery
	}{
		{&tg.AuthSentCodeTypeApp{}, CodeDeliveryApp},
		{&tg.AuthSentCodeTypeSMS{}, CodeDeliverySMS},
		{&tg.AuthSentCodeTypeCall{}, CodeDeliveryCall},
		{&tg.AuthSentCodeTypeFlashCall{}, CodeDeliveryFlashCall},
		{&tg.AuthSentCodeTypeMissedCall{}, CodeDeliveryMissedCall},
		{&tg.AuthSentCodeTypeEmailCode{}, CodeDeliveryEmail},
		{&tg.AuthSentCodeTypeFragmentSMS{}, CodeDeliveryFragment},
		{&tg.AuthSentCodeTypeFirebaseSMS{}, CodeDeliveryFirebase},
		{&tg.AuthSentCodeTypeSMSWord{}, CodeDeliverySMSWord},
		{&tg.AuthSentCodeTypeSMSPhrase{}, CodeDeliverySMSPhrase},
		{nil, CodeDeliveryUnknown},
	}
	for _, item := range cases {
		got := codeDeliveryFromSentType(item.typeClass)
		if got != item.want {
			t.Fatalf("渠道映射错误: %T -> %s, want %s", item.typeClass, got, item.want)
		}
	}
}

func TestCodeDeliveryFromCodeType(t *testing.T) {
	cases := []struct {
		typeClass tg.AuthCodeTypeClass
		want      CodeDelivery
	}{
		{&tg.AuthCodeTypeSMS{}, CodeDeliverySMS},
		{&tg.AuthCodeTypeCall{}, CodeDeliveryCall},
		{&tg.AuthCodeTypeFlashCall{}, CodeDeliveryFlashCall},
		{&tg.AuthCodeTypeMissedCall{}, CodeDeliveryMissedCall},
		{&tg.AuthCodeTypeFragmentSMS{}, CodeDeliveryFragment},
		{nil, CodeDeliveryUnknown},
	}
	for _, item := range cases {
		got := codeDeliveryFromCodeType(item.typeClass)
		if got != item.want {
			t.Fatalf("后续渠道映射错误: %T -> %s, want %s", item.typeClass, got, item.want)
		}
	}
}

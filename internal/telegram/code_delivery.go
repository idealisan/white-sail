package telegram

import (
	"github.com/gotd/td/tg"
)

// CodeDelivery 是语义化的验证码下发渠道；不泄漏任何用户消息内容。
type CodeDelivery string

const (
	CodeDeliveryUnknown    CodeDelivery = "unknown"
	CodeDeliveryApp        CodeDelivery = "app"
	CodeDeliverySMS        CodeDelivery = "sms"
	CodeDeliveryCall       CodeDelivery = "call"
	CodeDeliveryFlashCall  CodeDelivery = "flash_call"
	CodeDeliveryMissedCall CodeDelivery = "missed_call"
	CodeDeliveryEmail      CodeDelivery = "email"
	CodeDeliveryFragment   CodeDelivery = "fragment"
	CodeDeliveryFirebase   CodeDelivery = "firebase"
	CodeDeliverySMSWord    CodeDelivery = "sms_word"
	CodeDeliverySMSPhrase  CodeDelivery = "sms_phrase"
)

// SentCodeInfo 保存 SendCode 返回的可安全使用信息。Hash 只留在内存中，不写日志/State。
type SentCodeInfo struct {
	Hash         string
	Delivery     CodeDelivery
	NextDelivery CodeDelivery
	Timeout      int
}

func codeDeliveryFromSentType(t tg.AuthSentCodeTypeClass) CodeDelivery {
	switch t.(type) {
	case *tg.AuthSentCodeTypeApp:
		return CodeDeliveryApp
	case *tg.AuthSentCodeTypeSMS:
		return CodeDeliverySMS
	case *tg.AuthSentCodeTypeCall:
		return CodeDeliveryCall
	case *tg.AuthSentCodeTypeFlashCall:
		return CodeDeliveryFlashCall
	case *tg.AuthSentCodeTypeMissedCall:
		return CodeDeliveryMissedCall
	case *tg.AuthSentCodeTypeEmailCode:
		return CodeDeliveryEmail
	case *tg.AuthSentCodeTypeFragmentSMS:
		return CodeDeliveryFragment
	case *tg.AuthSentCodeTypeFirebaseSMS:
		return CodeDeliveryFirebase
	case *tg.AuthSentCodeTypeSMSWord:
		return CodeDeliverySMSWord
	case *tg.AuthSentCodeTypeSMSPhrase:
		return CodeDeliverySMSPhrase
	default:
		return CodeDeliveryUnknown
	}
}

func codeDeliveryFromCodeType(t tg.AuthCodeTypeClass) CodeDelivery {
	switch t.(type) {
	case *tg.AuthCodeTypeSMS:
		return CodeDeliverySMS
	case *tg.AuthCodeTypeCall:
		return CodeDeliveryCall
	case *tg.AuthCodeTypeFlashCall:
		return CodeDeliveryFlashCall
	case *tg.AuthCodeTypeMissedCall:
		return CodeDeliveryMissedCall
	case *tg.AuthCodeTypeFragmentSMS:
		return CodeDeliveryFragment
	default:
		return CodeDeliveryUnknown
	}
}

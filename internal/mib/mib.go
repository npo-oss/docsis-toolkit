package mib

// DOCS-IF3-MIB OIDs for DOCSIS modem management
const (
	DocsIf3CmSpectrumAnalysisCtrlCmdEnable                      = ".1.3.6.1.4.1.4491.2.1.20.1.34.1.0"
	DocsIf3CmSpectrumAnalysisCtrlCmdInactivityTimeout           = ".1.3.6.1.4.1.4491.2.1.20.1.34.2.0"
	DocsIf3CmSpectrumAnalysisCtrlCmdFirstSegmentCenterFrequency = ".1.3.6.1.4.1.4491.2.1.20.1.34.3.0"
	DocsIf3CmSpectrumAnalysisCtrlCmdLastSegmentCenterFrequency  = ".1.3.6.1.4.1.4491.2.1.20.1.34.4.0"
	DocsIf3CmSpectrumAnalysisCtrlCmdSegmentFrequencySpan        = ".1.3.6.1.4.1.4491.2.1.20.1.34.5.0"
	DocsIf3CmSpectrumAnalysisCtrlCmdNumBinsPerSegment           = ".1.3.6.1.4.1.4491.2.1.20.1.34.6.0"
	DocsIf3CmSpectrumAnalysisCtrlCmdWindowFunction              = ".1.3.6.1.4.1.4491.2.1.20.1.34.8.0"
	DocsIf3CmSpectrumAnalysisCtrlCmdNumberOfAverages            = ".1.3.6.1.4.1.4491.2.1.20.1.34.9.0"
	DocsIf3CmSpectrumAnalysisCtrlCmdFileEnable                  = ".1.3.6.1.4.1.4491.2.1.20.1.34.10.0"
	DocsIf3CmSpectrumAnalysisCtrlCmdFileName                    = ".1.3.6.1.4.1.4491.2.1.20.1.34.12.0"
	DocsIf3CmSpectrumAnalysisMeasTable                          = ".1.3.6.1.4.1.4491.2.1.20.1.35"
	DocsIf3CmSpectrumAnalysisMeasAmplitudeData                  = ".1.3.6.1.4.1.4491.2.1.20.1.35.1.2"
	DocsIf3CmSpectrumAnalysisMeasTotalSegmentPower              = ".1.3.6.1.4.1.4491.2.1.20.1.35.1.3"
)

const (
	DocsPnmCmCtlStatus                 = ".1.3.6.1.4.1.4491.2.1.27.1.2.1.3.0"
	DocsPnmBulkDestIpAddrType          = ".1.3.6.1.4.1.4491.2.1.27.1.1.1.1.0"
	DocsPnmBulkDestIpAddr              = ".1.3.6.1.4.1.4491.2.1.27.1.1.1.2.0"
	DocsPnmBulkDestPath                = ".1.3.6.1.4.1.4491.2.1.27.1.1.1.3.0"
	DocsPnmBulkUploadControl           = ".1.3.6.1.4.1.4491.2.1.27.1.1.1.4.0"
	DocsPnmCmUsPreEqFileName           = ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.10"
	DocsPnmCmUsPreEqFileEnable         = ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.1"
	DocsIf31CmUsOfdmaChanPreEqEnabled  = ".1.3.6.1.4.1.4491.2.1.28.1.13.1.11"
	DocsIf31CmUsOfdmaChanTxPower       = ".1.3.6.1.4.1.4491.2.1.28.1.13.1.10"
	DocsPnmCmDsConstDispTrigEnable     = ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.1"
	DocsPnmCmDsConstDispModOrderOffset = ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.2"
	DocsPnmCmDsConstDispNumSampleSymb  = ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.3"
	DocsPnmCmDsConstDispSelModOrder    = ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.4"
	DocsPnmCmDsConstDispMeasStatus     = ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.5"
	DocsPnmCmDsConstDispFileName       = ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.6"
	DocsPnmCmDsOfdmRxMerFileEnable     = ".1.3.6.1.4.1.4491.2.1.27.1.2.5.1.1"
	DocsPnmCmDsOfdmRxMerFileName       = ".1.3.6.1.4.1.4491.2.1.27.1.2.5.1.8"
)

const (
	DocsIfUpChannelType              = ".1.3.6.1.2.1.10.127.1.1.2.1.15"
	DocsIfUpChannelId                = ".1.3.6.1.2.1.10.127.1.1.2.1.1"
	DocsIfUpChannelFrequency         = ".1.3.6.1.2.1.10.127.1.1.2.1.2"
	DocsIfUpChannelWidth             = ".1.3.6.1.2.1.10.127.1.1.2.1.3"
	DocsIfUpChannelModulationProfile = ".1.3.6.1.2.1.10.127.1.1.2.1.4"
	DocsIf3CmStatusUsTxPower         = ".1.3.6.1.4.1.4491.2.1.20.1.2.1.1"
	DocsIf3CmStatusUsEqData          = ".1.3.6.1.4.1.4491.2.1.20.1.2.1.6"
	DocsIf3CmStatusUsT3Timeouts      = ".1.3.6.1.4.1.4491.2.1.20.1.2.1.2"
	DocsIf3CmStatusUsT4Timeouts      = ".1.3.6.1.4.1.4491.2.1.20.1.2.1.3"
	DocsIf3CmStatusUsRangingAborteds = ".1.3.6.1.4.1.4491.2.1.20.1.2.1.4"
	DocsIf3CmStatusUsRangingStatus   = ".1.3.6.1.4.1.4491.2.1.20.1.2.1.9"
)

// SNMPv2-MIB General OIDs
const (
	SysDescr      = ".1.3.6.1.2.1.1.1.0"
	SysUpTime     = ".1.3.6.1.2.1.1.3.0"
	SysContact    = ".1.3.6.1.2.1.1.4.0"
	SysName       = ".1.3.6.1.2.1.1.5.0"
	SysLocation   = ".1.3.6.1.2.1.1.6.0"
	IfPhysAddress = ".1.3.6.1.2.1.2.2.1.6"
	IfName        = ".1.3.6.1.2.1.31.1.1.1.1"
)

// DOCS-CABLE-DEVICE-MIB OIDs for modem details
const (
	DocsDevSerialNumber              = ".1.3.6.1.2.1.69.1.1.4.0"
	DocsDevMaxCpe                    = ".1.3.6.1.2.1.69.1.1.7.0"
	DocsDevSwServer                  = ".1.3.6.1.2.1.69.1.3.1.0"
	DocsDevSwFilename                = ".1.3.6.1.2.1.69.1.3.2.0"
	DocsDevSwAdminStatus             = ".1.3.6.1.2.1.69.1.3.3.0"
	DocsDevSwOperStatus              = ".1.3.6.1.2.1.69.1.3.4.0"
	DocsDevSwCurrentVers             = ".1.3.6.1.2.1.69.1.3.5.0"
	DocsDevSwServerTransportProtocol = ".1.3.6.1.2.1.69.1.3.8.0"
)

// DOCS-IF-MIB
const (
	DocsIfCmCmtsAddress                              = ".1.3.6.1.2.1.10.127.1.2.1.1.1"
	DocsIfDocsisBaseCapability                       = ".1.3.6.1.2.1.10.127.1.1.5.0"
	DocsIfCmStatusValue                              = ".1.3.6.1.2.1.10.127.1.2.2.1.1.2"
	DocsIfDownChannelId                              = ".1.3.6.1.2.1.10.127.1.1.1.1.1"
	DocsIfDownChannelFrequency                       = ".1.3.6.1.2.1.10.127.1.1.1.1.2"
	DocsIfDownChannelWidth                           = ".1.3.6.1.2.1.10.127.1.1.1.1.3"
	DocsIfDownChannelModulation                      = ".1.3.6.1.2.1.10.127.1.1.1.1.4"
	DocsIfDownChannelPower                           = ".1.3.6.1.2.1.10.127.1.1.1.1.6"
	DocsIfSigQExtUnerroreds                          = ".1.3.6.1.2.1.10.127.1.1.4.1.8"
	DocsIfSigQExtCorrecteds                          = ".1.3.6.1.2.1.10.127.1.1.4.1.9"
	DocsIfSigQExtUncorrectables                      = ".1.3.6.1.2.1.10.127.1.1.4.1.10"
	DocsIf3SignalQualityExtRxMER                     = ".1.3.6.1.4.1.4491.2.1.20.1.24.1.1"
	DocsIf3CmtsCmRegStatusValue                      = ".1.3.6.1.4.1.4491.2.1.20.1.3.1.6"
	DocsIfCmtsCmPtr                                  = ".1.3.6.1.2.1.10.127.1.3.7.1.2"
	DocsIfCmtsCmStatusMacAddress                     = ".1.3.6.1.2.1.10.127.1.3.3.1.2"
	DocsIfCmtsCmStatusIpAddress                      = ".1.3.6.1.2.1.10.127.1.3.3.1.3"
	DocsIfCmtsCmStatusValueLastUpdate                = ".1.3.6.1.2.1.10.127.1.3.3.1.22"
	DocsIfCmtsCmStatusDownChannelIfIndex             = ".1.3.6.1.2.1.10.127.1.3.3.1.4"
	DocsIfCmtsCmStatusUpChannelIfIndex               = ".1.3.6.1.2.1.10.127.1.3.3.1.5"
	DocsIf3CmtsCmRegStatusMdIfIndex                  = ".1.3.6.1.4.1.4491.2.1.20.1.3.1.7"
	DocsIf3MdUsToDsChMappingMdIfIndex                = ".1.3.6.1.4.1.4491.2.1.20.1.15.1.3"
	DocsIf3CmtsCmUsStatusRxPower                     = ".1.3.6.1.4.1.4491.2.1.20.1.4.1.3"
	DocsIf3CmtsCmUsStatusSignalNoise                 = ".1.3.6.1.4.1.4491.2.1.20.1.4.1.4"
	DocsIf3CmtsCmUsStatusUnerroreds                  = ".1.3.6.1.4.1.4491.2.1.20.1.4.1.7"
	DocsIf3CmtsCmUsStatusCorrecteds                  = ".1.3.6.1.4.1.4491.2.1.20.1.4.1.8"
	DocsIf3CmtsCmUsStatusUncorrectables              = ".1.3.6.1.4.1.4491.2.1.20.1.4.1.9"
	DocsIf3CmtsSignalQualityExtExpectedRxSignalPower = ".1.3.6.1.4.1.4491.2.1.20.1.25.1.2"
)

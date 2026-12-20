package mib

import "strings"

var oidNameMap = make(map[string]string)

var (
	DocsIf3CmSpectrumAnalysisCtrlCmdEnable                      = registerOID("docsIf3CmSpectrumAnalysisCtrlCmdEnable", ".1.3.6.1.4.1.4491.2.1.20.1.34.1.0")                      // refer to mib
	DocsIf3CmSpectrumAnalysisCtrlCmdInactivityTimeout           = registerOID("docsIf3CmSpectrumAnalysisCtrlCmdInactivityTimeout", ".1.3.6.1.4.1.4491.2.1.20.1.34.2.0")           // refer to mib
	DocsIf3CmSpectrumAnalysisCtrlCmdFirstSegmentCenterFrequency = registerOID("docsIf3CmSpectrumAnalysisCtrlCmdFirstSegmentCenterFrequency", ".1.3.6.1.4.1.4491.2.1.20.1.34.3.0") // refer to mib
	DocsIf3CmSpectrumAnalysisCtrlCmdLastSegmentCenterFrequency  = registerOID("docsIf3CmSpectrumAnalysisCtrlCmdLastSegmentCenterFrequency", ".1.3.6.1.4.1.4491.2.1.20.1.34.4.0")  // refer to mib
	DocsIf3CmSpectrumAnalysisCtrlCmdSegmentFrequencySpan        = registerOID("docsIf3CmSpectrumAnalysisCtrlCmdSegmentFrequencySpan", ".1.3.6.1.4.1.4491.2.1.20.1.34.5.0")        // refer to mib
	DocsIf3CmSpectrumAnalysisCtrlCmdNumBinsPerSegment           = registerOID("docsIf3CmSpectrumAnalysisCtrlCmdNumBinsPerSegment", ".1.3.6.1.4.1.4491.2.1.20.1.34.6.0")           // refer to mib
	DocsIf3CmSpectrumAnalysisCtrlCmdWindowFunction              = registerOID("docsIf3CmSpectrumAnalysisCtrlCmdWindowFunction", ".1.3.6.1.4.1.4491.2.1.20.1.34.8.0")              // refer to mib
	DocsIf3CmSpectrumAnalysisCtrlCmdNumberOfAverages            = registerOID("docsIf3CmSpectrumAnalysisCtrlCmdNumberOfAverages", ".1.3.6.1.4.1.4491.2.1.20.1.34.9.0")            // refer to mib
	DocsIf3CmSpectrumAnalysisCtrlCmdFileEnable                  = registerOID("docsIf3CmSpectrumAnalysisCtrlCmdFileEnable", ".1.3.6.1.4.1.4491.2.1.20.1.34.10.0")                 // refer to mib
	DocsIf3CmSpectrumAnalysisCtrlCmdFileName                    = registerOID("docsIf3CmSpectrumAnalysisCtrlCmdFileName", ".1.3.6.1.4.1.4491.2.1.20.1.34.12.0")                   // refer to mib
	DocsIf3CmSpectrumAnalysisMeasTable                          = registerOID("docsIf3CmSpectrumAnalysisMeasTable", ".1.3.6.1.4.1.4491.2.1.20.1.35")                              // refer to mib
	DocsIf3CmSpectrumAnalysisMeasAmplitudeData                  = registerOID("docsIf3CmSpectrumAnalysisMeasAmplitudeData", ".1.3.6.1.4.1.4491.2.1.20.1.35.1.2")                  // refer to mib
	DocsIf3CmSpectrumAnalysisMeasTotalSegmentPower              = registerOID("docsIf3CmSpectrumAnalysisMeasTotalSegmentPower", ".1.3.6.1.4.1.4491.2.1.20.1.35.1.3")              // refer to mib
	DocsPnmCmCtlStatus                                          = registerOID("docsPnmCmCtlStatus", ".1.3.6.1.4.1.4491.2.1.27.1.2.1.3.0")                                         // refer to mib
	DocsPnmBulkDestIpAddrType                                   = registerOID("docsPnmBulkDestIpAddrType", ".1.3.6.1.4.1.4491.2.1.27.1.1.1.1.0")                                  // refer to mib
	DocsPnmBulkDestIpAddr                                       = registerOID("docsPnmBulkDestIpAddr", ".1.3.6.1.4.1.4491.2.1.27.1.1.1.2.0")                                      // refer to mib
	DocsPnmBulkDestPath                                         = registerOID("docsPnmBulkDestPath", ".1.3.6.1.4.1.4491.2.1.27.1.1.1.3.0")                                        // refer to mib
	DocsPnmBulkUploadControl                                    = registerOID("docsPnmBulkUploadControl", ".1.3.6.1.4.1.4491.2.1.27.1.1.1.4.0")                                   // refer to mib
	DocsPnmCmUsPreEqFileName                                    = registerOID("docsPnmCmUsPreEqFileName", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.10")                                 // refer to mib
	DocsPnmCmUsPreEqFileEnable                                  = registerOID("docsPnmCmUsPreEqFileEnable", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.1")                                // refer to mib
	DocsPnmCmUsPreEqAmpRipplePkToPk                             = registerOID("docsPnmCmUsPreEqAmpRipplePkToPk", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.2")                           // refer to mib
	DocsPnmCmUsPreEqAmpRippleRms                                = registerOID("docsPnmCmUsPreEqAmpRippleRms", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.3")                              // refer to mib
	DocsPnmCmUsPreEqAmpSlope                                    = registerOID("docsPnmCmUsPreEqAmpSlope", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.4")                                  // refer to mib
	DocsPnmCmUsPreEqGrpDelayRipplePkToPk                        = registerOID("docsPnmCmUsPreEqGrpDelayRipplePkToPk", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.5")                      // refer to mib
	DocsPnmCmUsPreEqGrpDelayRippleRms                           = registerOID("docsPnmCmUsPreEqGrpDelayRippleRms", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.6")                         // refer to mib
	DocsPnmCmUsPreEqPreEqCoAdjStatus                            = registerOID("docsPnmCmUsPreEqPreEqCoAdjStatus", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.7")                          // refer to mib
	DocsPnmCmUsPreEqMeasStatus                                  = registerOID("docsPnmCmUsPreEqMeasStatus", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.8")                                // refer to mib
	DocsPnmCmUsPreEqAmpMean                                     = registerOID("docsPnmCmUsPreEqAmpMean", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.11")                                  // refer to mib
	DocsPnmCmUsPreEqGrpDelaySlope                               = registerOID("docsPnmCmUsPreEqGrpDelaySlope", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.12")                            // refer to mib
	DocsPnmCmUsPreEqGrpDelayMean                                = registerOID("docsPnmCmUsPreEqGrpDelayMean", ".1.3.6.1.4.1.4491.2.1.27.1.2.10.1.13")                             // refer to mib
	DocsIf31CmUsOfdmaChanPreEqEnabled                           = registerOID("docsIf31CmUsOfdmaChanPreEqEnabled", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.11")                          // refer to mib
	DocsIf31CmUsOfdmaChanTxPower                                = registerOID("docsIf31CmUsOfdmaChanTxPower", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.10")                               // refer to mib
	DocsIf31CmUsOfdmaChanSubcarrierZeroFreq                     = registerOID("docsIf31CmUsOfdmaChanSubcarrierZeroFreq", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.2")                     // Hz
	DocsIf31CmUsOfdmaChanFirstActiveSubcarrierNum               = registerOID("docsIf31CmUsOfdmaChanFirstActiveSubcarrierNum", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.3")               // index
	DocsIf31CmUsOfdmaChanLastActiveSubcarrierNum                = registerOID("docsIf31CmUsOfdmaChanLastActiveSubcarrierNum", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.4")                // index
	DocsIf31CmUsOfdmaChanNumActiveSubcarriers                   = registerOID("docsIf31CmUsOfdmaChanNumActiveSubcarriers", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.5")                   // count
	DocsIf31CmUsOfdmaChanSubcarrierSpacing                      = registerOID("docsIf31CmUsOfdmaChanSubcarrierSpacing", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.6")                      // kHz (enum)
	DocsIf31CmUsOfdmaChanCyclicPrefix                           = registerOID("docsIf31CmUsOfdmaChanCyclicPrefix", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.7")                           // samples @102.4Msps
	DocsIf31CmUsOfdmaChanRollOffPeriod                          = registerOID("docsIf31CmUsOfdmaChanRollOffPeriod", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.8")                          // samples
	DocsIf31CmUsOfdmaChanNumSymbolsPerFrame                     = registerOID("docsIf31CmUsOfdmaChanNumSymbolsPerFrame", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.9")                     // count
	DocsIf31CmUsOfdmaChanChannelId                              = registerOID("docsIf31CmUsOfdmaChanChannelId", ".1.3.6.1.4.1.4491.2.1.28.1.13.1.12")                             // channel id
	DocsPnmCmDsConstDispTrigEnable                              = registerOID("docsPnmCmDsConstDispTrigEnable", ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.1")                             // refer to mib
	DocsPnmCmDsConstDispModOrderOffset                          = registerOID("docsPnmCmDsConstDispModOrderOffset", ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.2")                         // refer to mib
	DocsPnmCmDsConstDispNumSampleSymb                           = registerOID("docsPnmCmDsConstDispNumSampleSymb", ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.3")                          // refer to mib
	DocsPnmCmDsConstDispSelModOrder                             = registerOID("docsPnmCmDsConstDispSelModOrder", ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.4")                            // refer to mib
	DocsPnmCmDsConstDispMeasStatus                              = registerOID("docsPnmCmDsConstDispMeasStatus", ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.5")                             // refer to mib
	DocsPnmCmDsConstDispFileName                                = registerOID("docsPnmCmDsConstDispFileName", ".1.3.6.1.4.1.4491.2.1.27.1.2.4.1.6")                               // refer to mib
	DocsIf31CmDsOfdmChanPlcFreq                                 = registerOID("docsIf31CmDsOfdmChanPlcFreq", ".1.3.6.1.4.1.4491.2.1.28.1.9.1.10")                                 // Hz, centre of the lowest subcarrier in the 6 MHz PLC block
	DocsPnmCmDsOfdmRxMerFileEnable                              = registerOID("docsPnmCmDsOfdmRxMerFileEnable", ".1.3.6.1.4.1.4491.2.1.27.1.2.5.1.1")                             // refer to mib
	DocsPnmCmDsOfdmRxMerFileName                                = registerOID("docsPnmCmDsOfdmRxMerFileName", ".1.3.6.1.4.1.4491.2.1.27.1.2.5.1.8")                               // refer to mib
	DocsIfUpChannelType                                         = registerOID("docsIfUpChannelType", ".1.3.6.1.2.1.10.127.1.1.2.1.15")                                            // https://oidref.com/1.3.6.1.2.1.10.127.1.1.2.1.15
	DocsIfUpChannelId                                           = registerOID("docsIfUpChannelId", ".1.3.6.1.2.1.10.127.1.1.2.1.1")                                               // https://oidref.com/1.3.6.1.2.1.10.127.1.1.2.1.1
	DocsIfUpChannelFrequency                                    = registerOID("docsIfUpChannelFrequency", ".1.3.6.1.2.1.10.127.1.1.2.1.2")                                        // https://oidref.com/1.3.6.1.2.1.10.127.1.1.2.1.2
	DocsIfUpChannelWidth                                        = registerOID("docsIfUpChannelWidth", ".1.3.6.1.2.1.10.127.1.1.2.1.3")                                            // https://oidref.com/1.3.6.1.2.1.10.127.1.1.2.1.3
	DocsIfUpChannelPreEqEnable                                  = registerOID("docsIfUpChannelPreEqEnable", ".1.3.6.1.2.1.10.127.1.1.2.1.19")                                     // TruthValue; at the CM: pre-EQ data received in a RNG-RSP since the last MAC reinit (RFC 4546)
	DocsIfUpChannelModulationProfile                            = registerOID("docsIfUpChannelModulationProfile", ".1.3.6.1.2.1.10.127.1.1.2.1.4")                                // https://oidref.com/1.3.6.1.2.1.10.127.1.1.2.1.4
	DocsIf3CmStatusUsTxPower                                    = registerOID("docsIf3CmStatusUsTxPower", ".1.3.6.1.4.1.4491.2.1.20.1.2.1.1")                                     // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.2.1.1
	DocsIf3CmStatusUsEqData                                     = registerOID("docsIf3CmStatusUsEqData", ".1.3.6.1.4.1.4491.2.1.20.1.2.1.6")                                      // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.2.1.6
	DocsIf3CmStatusUsT3Timeouts                                 = registerOID("docsIf3CmStatusUsT3Timeouts", ".1.3.6.1.4.1.4491.2.1.20.1.2.1.2")                                  // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.2.1.2
	DocsIf3CmStatusUsT4Timeouts                                 = registerOID("docsIf3CmStatusUsT4Timeouts", ".1.3.6.1.4.1.4491.2.1.20.1.2.1.3")                                  // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.2.1.3
	DocsIf3CmStatusUsRangingAborteds                            = registerOID("docsIf3CmStatusUsRangingAborteds", ".1.3.6.1.4.1.4491.2.1.20.1.2.1.4")                             // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.2.1.4
	DocsIf3CmStatusUsRangingStatus                              = registerOID("docsIf3CmStatusUsRangingStatus", ".1.3.6.1.4.1.4491.2.1.20.1.2.1.9")                               // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.2.1.9
	SysDescr                                                    = registerOID("sysDescr", ".1.3.6.1.2.1.1.1.0")                                                                   // https://oidref.com/1.3.6.1.2.1.1.1
	SysUpTime                                                   = registerOID("sysUpTime", ".1.3.6.1.2.1.1.3.0")                                                                  // https://oidref.com/1.3.6.1.2.1.1.3
	SysContact                                                  = registerOID("sysContact", ".1.3.6.1.2.1.1.4.0")                                                                 // https://oidref.com/1.3.6.1.2.1.1.4
	SysName                                                     = registerOID("sysName", ".1.3.6.1.2.1.1.5.0")                                                                    // https://oidref.com/1.3.6.1.2.1.1.5
	SysLocation                                                 = registerOID("sysLocation", ".1.3.6.1.2.1.1.6.0")                                                                // https://oidref.com/1.3.6.1.2.1.1.6
	IfPhysAddress                                               = registerOID("ifPhysAddress", ".1.3.6.1.2.1.2.2.1.6")                                                            // https://oidref.com/1.3.6.1.2.1.2.2.1.6
	IfName                                                      = registerOID("ifName", ".1.3.6.1.2.1.31.1.1.1.1")                                                                // https://oidref.com/1.3.6.1.2.1.31.1.1.1.1
	IfAlias                                                     = registerOID("ifAlias", ".1.3.6.1.2.1.31.1.1.1.18")                                                              // https://oidref.com/1.3.6.1.2.1.31.1.1.1.18
	DocsDevSerialNumber                                         = registerOID("docsDevSerialNumber", ".1.3.6.1.2.1.69.1.1.4.0")                                                   // https://oidref.com/1.3.6.1.2.1.69.1.1.4
	DocsDevMaxCpe                                               = registerOID("docsDevMaxCpe", ".1.3.6.1.2.1.69.1.1.7.0")                                                         // https://oidref.com/1.3.6.1.2.1.69.1.1.7
	DocsDevSwServer                                             = registerOID("docsDevSwServer", ".1.3.6.1.2.1.69.1.3.1.0")                                                       // https://oidref.com/1.3.6.1.2.1.69.1.3.1
	DocsDevSwFilename                                           = registerOID("docsDevSwFilename", ".1.3.6.1.2.1.69.1.3.2.0")                                                     // https://oidref.com/1.3.6.1.2.1.69.1.3.2
	DocsDevSwAdminStatus                                        = registerOID("docsDevSwAdminStatus", ".1.3.6.1.2.1.69.1.3.3.0")                                                  // https://oidref.com/1.3.6.1.2.1.69.1.3.3
	DocsDevSwOperStatus                                         = registerOID("docsDevSwOperStatus", ".1.3.6.1.2.1.69.1.3.4.0")                                                   // https://oidref.com/1.3.6.1.2.1.69.1.3.4
	DocsDevSwCurrentVers                                        = registerOID("docsDevSwCurrentVers", ".1.3.6.1.2.1.69.1.3.5.0")                                                  // https://oidref.com/1.3.6.1.2.1.69.1.3.5
	DocsDevSwServerTransportProtocol                            = registerOID("docsDevSwServerTransportProtocol", ".1.3.6.1.2.1.69.1.3.8.0")                                      // https://oidref.com/1.3.6.1.2.1.69.1.3.8
	DocsIfCmCmtsAddress                                         = registerOID("docsIfCmCmtsAddress", ".1.3.6.1.2.1.10.127.1.2.1.1.1")                                             // https://oidref.com/1.3.6.1.2.1.10.127.1.2.1.1.1
	DocsIfDocsisBaseCapability                                  = registerOID("docsIfDocsisBaseCapability", ".1.3.6.1.2.1.10.127.1.1.5.0")                                        // https://oidref.com/1.3.6.1.2.1.10.127.1.1.5
	DocsIfCmStatusValue                                         = registerOID("docsIfCmStatusValue", ".1.3.6.1.2.1.10.127.1.2.2.1.1.2")                                           // refer to mib
	DocsIfDownChannelId                                         = registerOID("docsIfDownChannelId", ".1.3.6.1.2.1.10.127.1.1.1.1.1")                                             // https://oidref.com/1.3.6.1.2.1.10.127.1.1.1.1.1
	DocsIfDownChannelFrequency                                  = registerOID("docsIfDownChannelFrequency", ".1.3.6.1.2.1.10.127.1.1.1.1.2")                                      // https://oidref.com/1.3.6.1.2.1.10.127.1.1.1.1.2
	DocsIfDownChannelWidth                                      = registerOID("docsIfDownChannelWidth", ".1.3.6.1.2.1.10.127.1.1.1.1.3")                                          // https://oidref.com/1.3.6.1.2.1.10.127.1.1.1.1.3
	DocsIfDownChannelModulation                                 = registerOID("docsIfDownChannelModulation", ".1.3.6.1.2.1.10.127.1.1.1.1.4")                                     // https://oidref.com/1.3.6.1.2.1.10.127.1.1.1.1.4
	DocsIfDownChannelPower                                      = registerOID("docsIfDownChannelPower", ".1.3.6.1.2.1.10.127.1.1.1.1.6")                                          // https://oidref.com/1.3.6.1.2.1.10.127.1.1.1.1.6
	DocsIfSigQExtUnerroreds                                     = registerOID("docsIfSigQExtUnerroreds", ".1.3.6.1.2.1.10.127.1.1.4.1.8")                                         // https://oidref.com/1.3.6.1.2.1.10.127.1.1.4.1.8
	DocsIfSigQExtCorrecteds                                     = registerOID("docsIfSigQExtCorrecteds", ".1.3.6.1.2.1.10.127.1.1.4.1.9")                                         // https://oidref.com/1.3.6.1.2.1.10.127.1.1.4.1.9
	DocsIfSigQExtUncorrectables                                 = registerOID("docsIfSigQExtUncorrectables", ".1.3.6.1.2.1.10.127.1.1.4.1.10")                                    // https://oidref.com/1.3.6.1.2.1.10.127.1.1.4.1.10
	DocsIf3SignalQualityExtRxMER                                = registerOID("docsIf3SignalQualityExtRxMER", ".1.3.6.1.4.1.4491.2.1.20.1.24.1.1")                                // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.24.1.1
	DocsIf3CmtsCmRegStatusValue                                 = registerOID("docsIf3CmtsCmRegStatusValue", ".1.3.6.1.4.1.4491.2.1.20.1.3.1.6")                                  // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.3.1.6
	DocsIfCmtsCmPtr                                             = registerOID("docsIfCmtsCmPtr", ".1.3.6.1.2.1.10.127.1.3.7.1.2")                                                 // https://oidref.com/1.3.6.1.2.1.10.127.1.3.7.1.2
	DocsIfCmtsCmStatusMacAddress                                = registerOID("docsIfCmtsCmStatusMacAddress", ".1.3.6.1.2.1.10.127.1.3.3.1.2")                                    // https://oidref.com/1.3.6.1.2.1.10.127.1.3.3.1.2
	DocsIfCmtsCmStatusIpAddress                                 = registerOID("docsIfCmtsCmStatusIpAddress", ".1.3.6.1.2.1.10.127.1.3.3.1.3")                                     // https://oidref.com/1.3.6.1.2.1.10.127.1.3.3.1.3
	DocsIfCmtsCmStatusValueLastUpdate                           = registerOID("docsIfCmtsCmStatusValueLastUpdate", ".1.3.6.1.2.1.10.127.1.3.3.1.22")                              // https://oidref.com/1.3.6.1.2.1.10.127.1.3.3.1.22
	DocsIfCmtsCmStatusDownChannelIfIndex                        = registerOID("docsIfCmtsCmStatusDownChannelIfIndex", ".1.3.6.1.2.1.10.127.1.3.3.1.4")                            // https://oidref.com/1.3.6.1.2.1.10.127.1.3.3.1.4
	DocsIfCmtsCmStatusUpChannelIfIndex                          = registerOID("docsIfCmtsCmStatusUpChannelIfIndex", ".1.3.6.1.2.1.10.127.1.3.3.1.5")                              // https://oidref.com/1.3.6.1.2.1.10.127.1.3.3.1.5
	DocsIf3CmtsCmRegStatusMdIfIndex                             = registerOID("docsIf3CmtsCmRegStatusMdIfIndex", ".1.3.6.1.4.1.4491.2.1.20.1.3.1.7")                              // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.3.1.7
	DocsIf3MdUsToDsChMappingMdIfIndex                           = registerOID("docsIf3MdUsToDsChMappingMdIfIndex", ".1.3.6.1.4.1.4491.2.1.20.1.15.1.3")                           // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.15.1.3
	DocsIf3CmtsCmUsStatusRxPower                                = registerOID("docsIf3CmtsCmUsStatusRxPower", ".1.3.6.1.4.1.4491.2.1.20.1.4.1.3")                                 // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.4.1.3
	DocsIf3CmtsCmUsStatusSignalNoise                            = registerOID("docsIf3CmtsCmUsStatusSignalNoise", ".1.3.6.1.4.1.4491.2.1.20.1.4.1.4")                             // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.4.1.4
	DocsIf3CmtsCmUsStatusUnerroreds                             = registerOID("docsIf3CmtsCmUsStatusUnerroreds", ".1.3.6.1.4.1.4491.2.1.20.1.4.1.7")                              // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.4.1.7
	DocsIf3CmtsCmUsStatusCorrecteds                             = registerOID("docsIf3CmtsCmUsStatusCorrecteds", ".1.3.6.1.4.1.4491.2.1.20.1.4.1.8")                              // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.4.1.8
	DocsIf3CmtsCmUsStatusUncorrectables                         = registerOID("docsIf3CmtsCmUsStatusUncorrectables", ".1.3.6.1.4.1.4491.2.1.20.1.4.1.9")                          // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.4.1.9
	DocsIf3CmtsSignalQualityExtExpectedRxSignalPower            = registerOID("docsIf3CmtsSignalQualityExtExpectedRxSignalPower", ".1.3.6.1.4.1.4491.2.1.20.1.25.1.2")            // https://oidref.com/1.3.6.1.4.1.4491.2.1.20.1.25.1.2
	DocsDevEventEntry                                           = registerOID("docsDevEventEntry", ".1.3.6.1.2.1.69.1.5.8.1")                                                     // RFC 4639
	BfcEventLogEntry                                            = registerOID("bfcEventLogEntry", ".1.3.6.1.4.1.4413.2.2.2.1.9.1.3.2.1")                                          // BRCM-BFC-MGMT-MIB
)

func NameForOID(oid string) string {
	normalized := normalizeOID(oid)
	if normalized == "" {
		return oid
	}

	for candidate := normalized; candidate != ""; {
		if name, ok := oidNameMap[candidate]; ok {
			suffix := strings.TrimPrefix(normalized, candidate)
			return name + suffix
		}
		idx := strings.LastIndex(candidate, ".")
		if idx <= 0 {
			break
		}
		candidate = candidate[:idx]
	}

	return oid
}

func normalizeOID(oid string) string {
	trimmed := strings.TrimSpace(oid)
	if trimmed == "" {
		return ""
	}
	if !strings.HasPrefix(trimmed, ".") {
		trimmed = "." + trimmed
	}
	if trimmed == "." {
		return ""
	}
	return trimmed
}

func registerOID(name, oid string) string {
	normalized := normalizeOID(oid)
	if normalized != "" {
		oidNameMap[normalized] = name
		return normalized
	}
	return oid
}

package audit

import (
	"database/sql"
	"encoding/json"
)

const (
	DefaultStandardCode = "GB 30871-2022"
	DefaultCategory     = "动火作业"
	ChecklistVersionV1  = "2022.1"
)

// GB30871HotWorkRules defines 18 high-priority mandatory rules from GB 30871-2022
// (《危险化学品企业特殊作业安全规范》) for hot-work SOP compliance gap checks.
func GB30871HotWorkRules() []ChecklistRule {
	return []ChecklistRule{
		{
			RuleID:           "GB30871-HW-01",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.1.1",
			Title:            "固定动火区外动火作业三级分类及升级管理",
			OfficialText:     "固定动火区外的动火作业分为特级动火、一级动火和二级动火三个级别；遇节假日、公休日、夜间或其他特殊情况，动火作业应升级管理。",
			CheckPoints:      []string{"明确划分特级、一级、二级动火三级分类", "规定节假日、公休日、夜间或其他特殊情况须升级管理"},
			LegacyTraps:      []string{"遗漏公休日或夜间升级管理要求", "沿用旧的特殊/一级/二级非规范称谓"},
			DefaultSeverity:  "high",
			SortOrder:        1,
		},
		{
			RuleID:           "GB30871-HW-02",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.1.2",
			Title:            "特级动火作业范围界定（含带压不置换、存有易燃易爆介质重大危险源罐区防火堤内）",
			OfficialText:     "特级动火作业是指在火灾爆炸危险场所处于运行状态下的生产装置设备、管道、储罐、容器等部位上进行的动火作业（包括带压不置换动火作业），以及存有易燃易爆介质的重大危险源罐区防火堤内的动火作业。",
			CheckPoints:      []string{"运行状态下的火灾爆炸危险场所装置/管道/储罐动火列为特级", "存有易燃易爆介质的重大危险源罐区防火堤内动火列为特级"},
			LegacyTraps:      []string{"2014版未将重大危险源罐区防火堤内动火单列为特级动火"},
			DefaultSeverity:  "high",
			SortOrder:        2,
		},
		{
			RuleID:           "GB30871-HW-03",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.4.2",
			Title:            "动火安全作业票有效期（特级/一级≤8h，二级≤72h）",
			OfficialText:     "特级、一级动火安全作业票有效期不应超过8h；二级动火安全作业票有效期不应超过72h。",
			CheckPoints:      []string{"特级和一级动火票有效期不超过8小时", "二级动火票有效期不超过72小时"},
			LegacyTraps:      []string{"错误写为一级动火票24小时或二级动火票7天"},
			DefaultSeverity:  "high",
			SortOrder:        3,
		},
		{
			RuleID:           "GB30871-HW-04",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.3.1",
			Title:            "动火分析与动火作业开始时间间隔（≤30min）",
			OfficialText:     "动火分析与动火作业间隔一般不超过30min，如现场条件不允许，间隔时间可适当放宽，但不应超过60min。",
			CheckPoints:      []string{"明确动火分析与动火作业开始间隔一般不超过30分钟", "明确特殊放宽上限不超过60分钟"},
			LegacyTraps:      []string{"旧版或企业旧制度常直接写为不超过60分钟而省略30分钟一般要求"},
			DefaultSeverity:  "high",
			SortOrder:        4,
		},
		{
			RuleID:           "GB30871-HW-05",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.3.1",
			Title:            "作业中断超30min重测与特级动火连续监测",
			OfficialText:     "作业中断时间超过30min，应重新进行动火分析，每日动火前均应进行动火分析；特级动火作业期间应连续进行监测。",
			CheckPoints:      []string{"规定作业中断超过30分钟必须重新动火分析", "规定每日动火前均须动火分析", "规定特级动火作业期间必须连续监测"},
			LegacyTraps:      []string{"GB 30871-2014 旧版为中断超过60min重新分析，2022版已收紧为30min"},
			DefaultSeverity:  "high",
			SortOrder:        5,
		},
		{
			RuleID:           "GB30871-HW-06",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.3.3",
			Title:            "可燃气体动火分析合格判定指标（LEL≥4%时≤0.5%，LEL<4%时≤0.2%）",
			OfficialText:     "动火分析合格标准为：当被测气体或蒸气的爆炸下限大于或等于4%时，其被测浓度应不大于0.5%（体积分数）；当被测气体或蒸气的爆炸下限小于4%时，其被测浓度应不大于0.2%（体积分数）。",
			CheckPoints:      []string{"明确爆炸下限≥4%时浓度≤0.5%", "明确爆炸下限<4%时浓度≤0.2%"},
			LegacyTraps:      []string{"仅笼统写“检测合格”而未写具体0.5%/0.2%阈值，或写错阈值"},
			DefaultSeverity:  "high",
			SortOrder:        6,
		},
		{
			RuleID:           "GB30871-HW-07",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.2.3",
			Title:            "设备管道可靠隔绝（盲板/拆管，严禁水封或关阀代替）",
			OfficialText:     "凡在盛有或盛装过助燃或易燃易爆危险化学品的设备、管道等生产、储存设施及本文件规定的火灾爆炸危险场所中生产设备上的动火作业，应将上述设备设施与生产系统彻底断开或隔离，不应以水封或仅关闭阀门代替盲板作为隔断措施。",
			CheckPoints:      []string{"要求设备管道与生产系统彻底断开或加盲板隔离", "明确禁止以水封或仅关闭阀门代替盲板"},
			LegacyTraps:      []string{"允许关闭双阀或水封替代盲板"},
			DefaultSeverity:  "high",
			SortOrder:        7,
		},
		{
			RuleID:           "GB30871-HW-08",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.2.5",
			Title:            "动火点周边可燃物清除及安全距离（10m/15m/30m）",
			OfficialText:     "动火点周围或其下方如有可燃物、电缆桥架、孔洞、窨井、地沟、水封设施、污水井等，应检查分析并采取清理或封盖等措施；对于动火点周围15m范围内有可能泄漏易燃、可燃物料的设备设施，应采取隔离措施；动火点30m内不应排放可燃气体，15m内不应排放可燃液体。",
			CheckPoints:      []string{"明确动火点周边10m/周围可燃物清理及孔洞窨井封盖", "明确30m内不排放可燃气体、15m内不排放可燃液体及15m内防泄漏隔离"},
			LegacyTraps:      []string{"缺失15m/30m排放限制或未提及窨井地沟封盖"},
			DefaultSeverity:  "high",
			SortOrder:        8,
		},
		{
			RuleID:           "GB30871-HW-09",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.2.10",
			Title:            "气瓶安全间距与防护（两瓶≥5m，距明火≥10m）",
			OfficialText:     "使用气焊、气割动火作业时，乙炔瓶应直立放置，不应卧放使用；氧气瓶与乙炔瓶的间距不应小于5m，二者与动火点间距不应小于10m，并应采取防晒和防倾倒措施；乙炔瓶应安装防回火装置。",
			CheckPoints:      []string{"氧气瓶与乙炔瓶间距≥5m", "气瓶距动火点≥10m", "乙炔瓶直立放置、装防回火装置且防晒防倾倒"},
			LegacyTraps:      []string{"距离写错或遗漏防回火装置、禁止卧放要求"},
			DefaultSeverity:  "high",
			SortOrder:        9,
		},
		{
			RuleID:           "GB30871-HW-10",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.2.15",
			Title:            "特级动火全程视频影像采集与保存",
			OfficialText:     "特级动火作业应采集全过程作业影像，且作业现场使用的摄录设备应为防爆型。",
			CheckPoints:      []string{"特级动火要求全过程影像/视频采集", "现场摄录设备须为防爆型"},
			LegacyTraps:      []string{"GB 30871-2014 无全程视频采集要求，旧SOP普遍缺失该条款"},
			DefaultSeverity:  "high",
			SortOrder:        10,
		},
		{
			RuleID:           "GB30871-HW-11",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "4.7",
			Title:            "监护人资质、全程监护与不得兼任要求",
			OfficialText:     "作业期间应设监护人。监护人应由具有生产（作业）实践经验的人员担任，并经专项培训考试合格，佩戴明显标识，持培训合格证上岗；监护人不应擅自离开作业现场且不应从事与监护无关的工作。",
			CheckPoints:      []string{"监护人经专项培训考核合格持证并佩戴明显标识", "全程在岗不得擅离，不得兼任作业或其他无关工作"},
			LegacyTraps:      []string{"未要求专项培训持证，或允许监护人临时兼任辅助施工"},
			DefaultSeverity:  "high",
			SortOrder:        11,
		},
		{
			RuleID:           "GB30871-HW-12",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "4.3",
			Title:            "特种作业人员持证上岗核验",
			OfficialText:     "参加作业的人员应经安全教育培训合格；涉及特种作业的人员应取得特种作业操作证，并在有效期内持证上岗。",
			CheckPoints:      []string{"明确动火（电焊、气焊等）人员须持有效特种作业操作证上岗", "作业前须核验证件有效性"},
			LegacyTraps:      []string{"未提及核验操作证有效期"},
			DefaultSeverity:  "medium",
			SortOrder:        12,
		},
		{
			RuleID:           "GB30871-HW-13",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "4.5",
			Title:            "作业前风险辨识（JSA）与安全技术交底",
			OfficialText:     "作业前，危险化学品企业应组织作业单位对作业现场和作业过程中可能存在的危险有害因素进行辨识，开展作业危害分析，制定相应的安全风险管控措施，并对作业人员进行安全交底。",
			CheckPoints:      []string{"动火前开展危害辨识/风险评估（JSA）并落实管控措施", "向作业人员和监护人进行现场安全交底并签字确认"},
			LegacyTraps:      []string{"仅做口头交代未形成风险辨识与安全交底记录"},
			DefaultSeverity:  "medium",
			SortOrder:        13,
		},
		{
			RuleID:           "GB30871-HW-14",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.2.12",
			Title:            "五级及以上大风停止露天动火作业",
			OfficialText:     "五级风以上（含五级风）天气，原则上禁止露天动火作业；因生产确需动火，动火作业应升级管理。",
			CheckPoints:      []string{"规定五级及以上大风原则上禁止露天动火", "确需动火须执行升级管理"},
			LegacyTraps:      []string{"误写为六级风以上禁止露天动火"},
			DefaultSeverity:  "medium",
			SortOrder:        14,
		},
		{
			RuleID:           "GB30871-HW-15",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.4.1",
			Title:            "一处一证与作业内容/地点变更重新办票",
			OfficialText:     "在生产、使用、储存氧气的设备上进行动火作业时，设备内氧含量不应超过23.5%（体积分数）；一个动火点一张动火安全作业票，作业内容、地点变更或超过有效期应重新办理安全作业票。",
			CheckPoints:      []string{"明确一个动火点一张作业票（一处一证）", "规定作业内容、地点变更或超时须重新办票"},
			LegacyTraps:      []string{"允许同一张票覆盖多个车间或直接涂改延期"},
			DefaultSeverity:  "medium",
			SortOrder:        15,
		},
		{
			RuleID:           "GB30871-HW-16",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.4.3",
			Title:            "分级审批权限与现场核查签发",
			OfficialText:     "特级动火作业由企业主管领导审批；一级动火作业由安全管理部门审批；二级动火作业由动火点所在车间审批；审批人应到现场核查安全措施落实情况后方可签发。",
			CheckPoints:      []string{"明确特级/一级/二级动火对应分层审批权限", "明确签发前须现场核实安全措施落实情况"},
			LegacyTraps:      []string{"未明确特级动火须企业主管领导审批或允许不见现场远程代签"},
			DefaultSeverity:  "high",
			SortOrder:        16,
		},
		{
			RuleID:           "GB30871-HW-17",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.3.2",
			Title:            "较大设备/管道多点取样代表性要求",
			OfficialText:     "在较大的设备内动火作业，应采取上、中、下取样；在较长的物料管线上动火，应在彻底隔绝区域内分段采样，确保样品具有代表性。",
			CheckPoints:      []string{"较大设备内动火须上、中、下多点取样", "长管线须在隔绝区段分段取样"},
			LegacyTraps:      []string{"只要求单点便携仪抽测，未要求设备内上中下分层取样"},
			DefaultSeverity:  "medium",
			SortOrder:        17,
		},
		{
			RuleID:           "GB30871-HW-18",
			ChecklistVersion: ChecklistVersionV1,
			StandardCode:     DefaultStandardCode,
			Category:         DefaultCategory,
			ClauseID:         "5.2.13",
			Title:            "动火完毕现场清理、火种复查与完工验收",
			OfficialText:     "动火完毕应清理现场，确认无残留火种后方可离开；作业结束后，作业单位和属地单位共同检查验收并关闭安全作业票。",
			CheckPoints:      []string{"完工后彻底清理现场并确认无遗留火种", "双方联合检查验收并签字关闭作业票"},
			LegacyTraps:      []string{"仅要求作业人员自行撤离，无火种复查和关票验收闭环"},
			DefaultSeverity:  "medium",
			SortOrder:        18,
		},
	}
}

func SeedChecklists(database *sql.DB) error {
	rules := GB30871HotWorkRules()
	tx, err := database.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, r := range rules {
		cpJSON, _ := json.Marshal(r.CheckPoints)
		ltJSON, _ := json.Marshal(r.LegacyTraps)
		_, err := tx.Exec(`INSERT INTO audit_checklists(
			rule_id, checklist_version, standard_code, category, clause_id, title,
			official_text, check_points, legacy_traps, default_severity, sort_order
		) VALUES(?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(rule_id) DO UPDATE SET
			checklist_version=excluded.checklist_version,
			standard_code=excluded.standard_code,
			category=excluded.category,
			clause_id=excluded.clause_id,
			title=excluded.title,
			official_text=excluded.official_text,
			check_points=excluded.check_points,
			legacy_traps=excluded.legacy_traps,
			default_severity=excluded.default_severity,
			sort_order=excluded.sort_order`,
			r.RuleID, r.ChecklistVersion, r.StandardCode, r.Category, r.ClauseID, r.Title,
			r.OfficialText, string(cpJSON), string(ltJSON), r.DefaultSeverity, r.SortOrder,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MarkInterruptedJobs transitions any jobs left in "running" state from a previous crash/restart
// into "interrupted" so UI never gets stuck waiting on dead goroutines.
func MarkInterruptedJobs(database *sql.DB) error {
	_, err := database.Exec(`UPDATE audit_jobs
		SET status=?, error_message=CASE WHEN error_message='' THEN '服务重启导致任务中断，请重新发起体检' ELSE error_message END, updated_at=CURRENT_TIMESTAMP
		WHERE status=?`, JobInterrupted, JobRunning)
	return err
}

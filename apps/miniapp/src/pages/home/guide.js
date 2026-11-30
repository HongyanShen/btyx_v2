const { AssignmentStatus, EnrollmentStatus } = require("../../services/generated/enums");
const { marketingTaskStatus } = require("../../services/marketing-task-status");

function homeGuide(user, assignment, distributionBlocked = false, groups = []) {
  const enrolled = user?.status === EnrollmentStatus.EnrollmentApproved;
  const ready = enrolled && user.consented;
  const steps = [
    { label: "报名分发员", done: enrolled },
    { label: "领今日任务", done: groups.length > 0 || !!assignment || distributionBlocked },
    {
      label: groups.length ? "继续做任务" : "发完交链接",
      labelEnd: groups.length ? "" : "拿奖励",
      done: !groups.length && !!assignment?.submissions?.some((submission) => submission.settled),
    },
  ];

  let action = "enrollment";
  let label = "第一步：报名营销分发员";

  if (!user) {
    action = "login";
    label = "登录后报名营销分发员";
  } else if (user.blocked) {
    action = "blocked";
    label = "账号已暂停领取";
  } else if (user.status === EnrollmentStatus.EnrollmentPending) {
    label = "报名审核中，去看看";
  } else if (user.status === EnrollmentStatus.EnrollmentRejected) {
    label = "报名没通过，查看原因";
  } else if (enrolled && !ready) {
    action = "agreement";
    label = "去同意《营销分发任务协议》";
  } else if (ready && groups.length) {
    action = "resume";
    label = "第三步：继续做任务";
  } else if (assignment) {
    action = "assignment";
    label = "第三步：把任务做完，交链接";
    if (assignment.status === AssignmentStatus.AssignmentExpired) {
      label = "今日任务已失效，查看记录";
    } else if (assignment.submissions?.some((submission) => submission.url)) {
      label = "查看今日任务与审核进度";
    }
  } else if (ready && distributionBlocked) {
    action = "creative";
    label = "查看已领创作任务";
  } else if (ready) {
    action = "tasks";
    label = "第二步：领今日任务";
  }

  return { action, label, steps };
}

module.exports = { homeGuide, marketingTaskStatus };

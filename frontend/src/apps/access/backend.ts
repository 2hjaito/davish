// The Davish Access calls, or sample data in the plain browser preview.
import * as api from '../../lib/api/access'
import { hasRuntime } from '../../lib/api/runtime'
import * as mock from './mock'

export const backend = hasRuntime
  ? api
  : {
      ...api,
      accessView: mock.view,
      accessLogins: mock.logins,
      accessScan: mock.scan,
      accessPlanUser: mock.planUser,
      accessListRemoval: mock.removal,
      accessOpenRequest: mock.askView,
      accessLog: mock.log,
      accessMembers: mock.members,
      accessPreviewInvite: mock.invitePreview,
      accessGrant: mock.grant,
      accessInvite: () => mock.text('invite'),
      accessAsk: async () => ({ request: await mock.text('request'), sent: true }),
      accessApprove: async () => ({ reply: await mock.text('reply'), sent: true }),
      accessPending: async () => [await mock.text('request')],
      accessCheckInbox: async () => ({ requests: 1, granted: [], lists: 0 }),
      accessShared: mock.shared,
      accessShare: async (members: string[]) => members,
      accessAddShared: mock.nothing,
      accessQR: async () => '',
      accessSetup: mock.nothing,
      accessRemoveSetup: mock.nothing,
      accessCreateUser: mock.nothing,
      accessRemoveUser: async () => '',
      accessPlanRevoke: async () => ({
        command: "sudo -n sh -c 'ssh-keygen -k -u …'",
        terminal: '',
      }),
      accessRevoke: mock.nothing,
      accessPin: async () => (await mock.members())[0],
      accessUnpin: mock.nothing,
      accessAcceptInvite: mock.nothing,
      accessAnswer: mock.grant,
      accessGroups: async () => [],
      accessSaveGroup: async (name: string, journal: boolean) => ({ name, journal, servers: {} }),
      accessDeleteGroup: mock.nothing,
      accessPlanGroup: async () => {
        const p = (await mock.planUser()).create
        return { setUp: p, remove: p, list: p }
      },
      accessSetUpGroup: mock.nothing,
      accessPlanGroupChange: mock.groupChange,
      accessChangeGroup: mock.nothing,
      accessListGroupRemoval: mock.groupRemoval,
      accessRemoveGroup: mock.nothing,
      accessInviteToGroup: async () => {
        const text = await mock.text('ginvite')
        return { text, link: 'https://davish.app/join#' + text, expires: 0 }
      },
      accessPendingJoins: async () => [await mock.text('join')],
      accessOpenJoin: mock.joinView,
      accessMatchJoin: async () => (await mock.members())[0],
      accessApproveJoin: async () => (await mock.members())[0],
      accessSendInvite: async () => ({ request: await mock.text('invite'), sent: true }),
      accessPreviewGroupInvite: mock.groupInvitePreview,
      accessJoinGroup: async () => ({ request: await mock.text('join'), sent: true }),
      accessOffers: async () => [],
      accessPendingViews: mock.pendingViews,
      accessApproveMany: async (texts: string[]) =>
        texts.map((text, i) => ({ text, reply: 'DAVISH-ACCESS1:reply.demo', sent: i === 0 })),
      accessDropOffer: mock.nothing,
    }

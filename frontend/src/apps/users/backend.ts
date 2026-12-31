// The Users calls, or sample data in the plain browser preview.
import * as api from '../../lib/api/users'
import { hasRuntime } from '../../lib/api/runtime'
import * as mock from './mock'

export const backend = hasRuntime
  ? api
  : {
      ...api,
      usersList: mock.list,
      usersReadGrants: mock.readGrants,
      usersPlanCreate: mock.planCreate,
      usersCreate: mock.nothing,
      usersPlanGrants: mock.planGrants,
      usersApplyGrants: mock.nothing,
      usersReadRemoval: mock.readRemoval,
      usersPlanRemove: mock.planRemove,
      usersRemove: async () => '',
    }

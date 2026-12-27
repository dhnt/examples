# Paid work repository access (Sprint 988, part A)

1. Onboarding records the approved GitHub account and repository only after owner identity, worker identity, consent, and active selected circle membership are checked.
2. Onboarding, including a retry or an account that is already a collaborator, never invites a collaborator, changes repository permissions, or grants write access.
3. Circle membership alone grants no repository access.
4. A public repository is contributed to through the contractor's fork and a pull request to the owner repository. Submission pushes only to the approved account's fork. Onboarding refuses a repository owned by the contractor's GitHub login, regardless of case, and verifies public visibility before changing anything.
5. The selected contractor cannot merge or accept their own submission; the owner approval path remains owner guarded.
6. The pull request head must match the submitted revision, target the approved repository's default branch, and be open or merged. A changed head, wrong base, or closed pull request is not delivered.
7. Part A onboarding and submission cover public repositories only. A private repository cannot be forked by a contractor without the read access planned for part B; this part makes no private repository grants.

Open for part B: `job approve` does not re-read the pull request or tie the approved commit to the submitted proposal. Until that is fixed, the owner compares the pull request and commit with the submitted proposal by hand before approval.

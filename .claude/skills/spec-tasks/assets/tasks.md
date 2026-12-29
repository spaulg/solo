# Tasks: <Feature name>

Spec: ./spec.md · Plan: ./plan.md

## Tasks

In the order they must be done. Each task references the acceptance criteria it helps to satisfy or, if there are none, the requirement or constraint that needs it. Mark a task that writes a failing test with the task that makes it pass.

- [ ] T1 (R1): <Change to existing code that later tasks need>
    - Files: ...
    - Done when: ...
- [ ] T2 (AC1): Write a failing test for ... (fails until T3)
    - Files: ...
    - Done when: the test compiles, and fails because ...
- [ ] T3 (AC1): Implement ...
    - Files: ...
    - Done when: the test from T2 passes
- [ ] T4: Update the documentation listed in the plan
    - Files: ...
    - Done when: the statements listed in the plan are correct
- [ ] T5: Run `make lint` and `make test`
    - Done when: both pass

## Manual checks

The manual checks in the plan, which has the steps and expected results. The owner runs them after the last task, and only the owner can confirm them.

- [ ] M1 (AC2): <What it checks>

# Requirement: /goal Command

## Overview
Implement a `/goal` command that allows the user to specify a long-term objective. The EVA agent should then enter an iterative loop, performing multiple steps (tool calls, thinking, actions) until the objective is fully achieved.

## Functional Requirements
- **Command Syntax:** `/goal <description of the objective>`
- **Iterative Loop:**
    - The agent must be able to perform multiple turns of execution without further user intervention.
    - The loop should continue until the agent signals completion or a safety limit is reached.
    - Safety limit: Default max iterations should be higher than normal (e.g., 50 iterations).
- **Goal Completion:**
    - The agent should be instructed to signal completion explicitly (e.g., by including "GOAL_REACHED" in its final response).
- **Interfaces:**
    - **Web Interface:** Users can type `/goal ...` in the chat input. The UI should indicate that a goal is in progress.
    - **Telegram Bot:** Users can send `/goal ...` to the bot. The bot should acknowledge the goal and provide updates.
- **Progress Tracking:**
    - The agent should update the Kanban board as it progresses through sub-tasks of the goal.
    - Each iteration's output should be logged and optionally sent to the user (if configured).

## Technical Implementation
- Modify `internal/agent/executor.go` to support a "Goal Mode" with a higher iteration limit.
- Update `internal/telegram/handler.go` to parse the `/goal` command.
- Update `internal/server/web.go` to handle `/goal` commands from the Web UI.
- Update the system prompt to include instructions for Goal Mode and the "GOAL_REACHED" signal.

## Acceptance Criteria
- [ ] Users can start a goal via `/goal create a full web app` in Telegram.
- [ ] Users can start a goal via the Web UI.
- [ ] The agent continues to execute tool calls (bash, file creation, etc.) automatically.
- [ ] The agent stops and reports success when the goal is achieved.
- [ ] The agent stops if it hits the maximum iteration limit to prevent infinite loops.

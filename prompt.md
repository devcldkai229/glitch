## Additional Requirement — Real Backend API Integration

The GLITCH Login frontend must be designed to integrate with the REAL Go authentication backend.

Before implementation:

1. Inspect the existing Login API contracts and actual backend implementation.
2. Identify the real authentication endpoints, request/response DTOs, cookie/session behavior, and error formats.
3. Reuse the existing frontend API client conventions.
4. Implement a typed `RealAuthAdapter` that communicates with the backend through the configured Traefik/API origin.
5. Preserve the Aceternity progressive Login UI.

### Login behavior

When the user expands "Continue with Email", do not call any API.

When the user clicks "Sign in":

- Validate email and password.
- Send a real HTTP request to the existing Login endpoint.
- Handle pending, success and error states.
- Respect secure HttpOnly session cookies if the backend uses them.
- Do not manually store Cognito access/refresh tokens in localStorage.
- Fetch the authenticated session and onboarding status from the real backend.
- Redirect users with incomplete onboarding to the onboarding wizard.
- Redirect users with completed onboarding to the existing GLITCH application route.
- Handle unverified accounts by navigating to the existing Verify Email flow.

### Real and Mock Modes

Implement two isolated adapters:

- `RealAuthAdapter`: real backend requests.
- `MockAuthAdapter`: development-only UI testing.

Use explicit configuration:

`NEXT_PUBLIC_AUTH_MODE=real | mock`

Requirements:

- Real mode must not silently fall back to mock.
- Mock mode must be unavailable in production builds.
- Never create fake authenticated sessions that bypass protected routes.
- If the backend endpoint is unavailable, show a real connection error instead of simulated success.
- Do not invent or duplicate backend APIs.

### Social Login

Keep GitHub and Google buttons in the UI.

Only perform real OAuth redirects when the corresponding Cognito identity providers and backend flows are configured.

Otherwise, limit them to explicitly labeled development previews. In production, unavailable providers must not appear functional.

### Scope

Do not redesign Register, Verify Email or Onboarding.

Do not modify Go backend services, Cognito Terraform, or infrastructure. Report missing API contracts for the backend agent to implement.

The final result must preserve the approved Login UI while supporting real API integration without changing its visual design.
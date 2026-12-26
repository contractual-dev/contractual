import { Given, Then } from '../support/project.js';

Given('the native CLI runs without Node or npm in a clean checkout', ({ project }) => {
  project.init();
});

Given(
  'it has a fresh home and cache, closed stdin, no credentials and no network access',
  ({ project }) => {
    project.isolate();
  }
);

Given('I monitor all network attempts and capture stdout and stderr separately', ({ project }) => {
  project.monitor();
});

Then('the CLI attempts no network requests and installs nothing', ({ project }) => {
  project.expectOffline(1);
  project.expectNoInstall();
});

Then(
  'all files including ignored and untracked files, the Git index and refs remain unchanged',
  ({ project }) => {
    project.expectUnchanged();
  }
);

Then('neither check attempts a network request', ({ project }) => {
  project.expectOffline(2);
});

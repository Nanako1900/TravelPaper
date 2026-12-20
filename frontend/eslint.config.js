import js from '@eslint/js'
import jsxA11y from 'eslint-plugin-jsx-a11y'
import reactHooks from 'eslint-plugin-react-hooks'
import { reactRefresh } from 'eslint-plugin-react-refresh'
import { defineConfig, globalIgnores } from 'eslint/config'
import globals from 'globals'
import tseslint from 'typescript-eslint'

export default defineConfig([
  globalIgnores(['dist', 'dist-mock', 'coverage', 'node_modules']),
  {
    files: ['**/*.{ts,tsx}'],
    extends: [
      js.configs.recommended,
      tseslint.configs.recommended,
      reactHooks.configs.flat['recommended-latest'],
      reactRefresh.configs.vite(),
      jsxA11y.flatConfigs.recommended,
    ],
    languageOptions: {
      ecmaVersion: 2023,
      globals: globals.browser,
    },
    rules: {
      '@typescript-eslint/no-unused-vars': ['error', { argsIgnorePattern: '^_', varsIgnorePattern: '^_' }],
      '@typescript-eslint/consistent-type-imports': 'error',
      'no-restricted-syntax': [
        'error',
        {
          // Copy lives in src/copy; see README "how to add a page".
          selector: 'JSXText[value=/[\\u4e00-\\u9fff]/]',
          message: 'User-facing Chinese text belongs in src/copy/, not inline in JSX.',
        },
        {
          selector: 'JSXAttribute > Literal[value=/[\\u4e00-\\u9fff]/]',
          message: 'User-facing Chinese text belongs in src/copy/, not inline in JSX attributes.',
        },
      ],
    },
  },
  {
    // A page folder never imports from another page folder (README "Where shared code goes").
    files: ['src/pages/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: ['@/pages/*', '../*'],
              message: 'Pages do not import from other pages. Move shared code to components/, features/ or lib/.',
            },
          ],
        },
      ],
    },
  },
  {
    // Shared code never reaches into a page; only app/routes.tsx imports pages.
    files: ['src/{api,components,copy,features,layouts,lib,mocks,test}/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        { patterns: [{ group: ['@/pages/*'], message: 'Shared code does not import from pages.' }] },
      ],
    },
  },
  {
    // Fixtures and tests may contain Chinese literals; page components may not.
    files: ['src/mocks/**', '**/*.test.{ts,tsx}', 'src/test/**'],
    rules: { 'no-restricted-syntax': 'off' },
  },
])

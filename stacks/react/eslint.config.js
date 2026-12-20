export default [
  {
    files: [
      'src/**/*.{ts,tsx,js,jsx,mjs,cjs}',
      'app/**/*.{ts,tsx,js,jsx,mjs,cjs}',
    ],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [
            {
              name: 'react',
              importNames: ['useEffect', 'useLayoutEffect'],
              message:
                'useEffect está prohibido en código de producto. Calcula valores derivados en render, usa manejadores de eventos (onClick, etc.) o CSS/APIs declarativas.',
            },
          ],
        },
      ],
      'no-restricted-syntax': [
        'error',
        {
          selector:
            "CallExpression[callee.property.name=/^use(Layout)?Effect$/]",
          message:
            'React.useEffect / React.useLayoutEffect están prohibidos en código de producto.',
        },
      ],
    },
  },
];
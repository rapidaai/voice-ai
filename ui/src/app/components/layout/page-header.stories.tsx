import type { Meta, StoryObj } from '@storybook/react-vite';
import { Add, Enterprise } from '@carbon/icons-react';
import { Button, Tag } from '@/app/components/ui/primitives/carbon';
import { PageHeader } from './page-header';

const meta = {
  title: 'Layout/PageHeader',
  component: PageHeader,
  tags: ['autodocs'],
  args: {
    title: 'Organization settings',
    description: 'Acme',
    pageActions: (
      <Button kind="tertiary" size="md" renderIcon={Enterprise}>
        My organizations
      </Button>
    ),
  },
} satisfies Meta<typeof PageHeader>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};

export const TitleOnly: Story = {
  args: {
    title: 'Audit activity',
    description: undefined,
    pageActions: undefined,
  },
};

export const MultipleActions: Story = {
  args: {
    title: 'Projects',
    description: 'Manage the projects in your organization.',
    contextualActions: <Tag size="sm">12 projects</Tag>,
    pageActions: (
      <>
        <Button kind="tertiary" size="md">
          View activity
        </Button>
        <Button size="md" renderIcon={Add}>
          Create project
        </Button>
      </>
    ),
  },
};

export const LongTitle: Story = {
  args: {
    title: 'Customer experience and voice operations across regional teams',
    description:
      'Review the settings and shared resources for this organization.',
  },
};

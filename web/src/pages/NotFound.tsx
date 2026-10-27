import { Link } from 'react-router'
import { Compass } from 'lucide-react'
import { Button, EmptyState } from '@/components/ui'

export default function NotFound() {
  return (
    <EmptyState
      icon={<Compass />}
      title="Page not found"
      description="This page does not exist. Use the sidebar or press Ctrl+K to search."
      action={
        <Link to="/">
          <Button variant="primary">Go to the dashboard</Button>
        </Link>
      }
    />
  )
}

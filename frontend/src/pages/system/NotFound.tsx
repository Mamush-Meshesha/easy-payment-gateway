import { Compass } from 'lucide-react';
import { Link } from 'react-router-dom';
import { buttonVariants } from '@/components/ui/button';
import { useSession } from '@/hooks/useSession';
import { homePath } from '@/lib/session';
import { StatusPage } from './StatusPage';

export default function NotFound() {
  const { user } = useSession();
  return (
    <div className="min-h-screen bg-background text-foreground">
      <StatusPage
        code="404"
        title="Page not found"
        description="The page you are looking for does not exist or has moved."
        icon={Compass}
        actions={
          <Link to={user ? homePath(user) : '/'} className={buttonVariants()}>
            {user ? 'Back to dashboard' : 'Go to home page'}
          </Link>
        }
      />
    </div>
  );
}
